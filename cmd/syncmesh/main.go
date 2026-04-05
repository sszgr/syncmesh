package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sszgr/syncmesh/internal/netapi"
	"github.com/sszgr/syncmesh/internal/peer"
	"github.com/sszgr/syncmesh/internal/store"
	"github.com/sszgr/syncmesh/internal/syncer"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	root, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	repo := store.New(root)

	cmd := os.Args[1]
	switch cmd {
	case "init":
		err = runInit(repo)
	case "peer":
		err = runPeer(root, os.Args[2:])
	case "serve":
		err = runServe(repo, os.Args[2:])
	case "sync":
		err = runSync(root, repo, os.Args[2:])
	case "status":
		err = runStatus(root, repo, os.Args[2:])
	case "config":
		err = runConfig(repo, os.Args[2:])
	default:
		usage()
		os.Exit(1)
	}

	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Println("syncmesh CLI")
	fmt.Println("Usage:")
	fmt.Println("  syncmesh init")
	fmt.Println("  syncmesh peer add <name> <addr>")
	fmt.Println("  syncmesh peer remove <name>")
	fmt.Println("  syncmesh peer list")
	fmt.Println("  syncmesh config set-token <token>")
	fmt.Println("  syncmesh config show")
	fmt.Println("  syncmesh serve [--addr :9000] [--read-only] [--auth-token token]")
	fmt.Println("  syncmesh sync [--dry-run] [--peer name1,name2] [--verbose] [--auth-token token]")
	fmt.Println("  syncmesh status [--peer name1,name2] [--verbose] [--auth-token token]")
	fmt.Println("Auth token precedence: --auth-token > SYNCMESH_AUTH_TOKEN > .sync/config.json")
}

func runInit(repo *store.Repo) error {
	if repo.IsInitialized() {
		return errors.New("repository already initialized")
	}
	if err := repo.Init(); err != nil {
		return err
	}
	fmt.Println("Initialized .sync in", filepath.Clean("."))
	return nil
}

func runPeer(root string, args []string) error {
	if len(args) < 1 {
		return errors.New("peer command required: add/remove/list")
	}

	pf, err := peer.Load(root)
	if err != nil {
		return err
	}

	sub := args[0]
	switch sub {
	case "add":
		if len(args) != 3 {
			return errors.New("usage: syncmesh peer add <name> <addr>")
		}
		name := args[1]
		addr := args[2]
		for _, p := range pf.Peers {
			if p.Name == name {
				return fmt.Errorf("peer already exists: %s", name)
			}
		}
		pf.Peers = append(pf.Peers, peer.Peer{Name: name, Addr: addr})
		if err := peer.Save(root, pf); err != nil {
			return err
		}
		fmt.Printf("Peer added: %s -> %s\n", name, addr)
	case "remove":
		if len(args) != 2 {
			return errors.New("usage: syncmesh peer remove <name>")
		}
		name := args[1]
		filtered := make([]peer.Peer, 0, len(pf.Peers))
		found := false
		for _, p := range pf.Peers {
			if p.Name == name {
				found = true
				continue
			}
			filtered = append(filtered, p)
		}
		if !found {
			return fmt.Errorf("peer not found: %s", name)
		}
		pf.Peers = filtered
		if err := peer.Save(root, pf); err != nil {
			return err
		}
		fmt.Printf("Peer removed: %s\n", name)
	case "list":
		for _, p := range pf.Peers {
			fmt.Printf("%s\t%s\n", p.Name, p.Addr)
		}
	default:
		return errors.New("unknown peer command")
	}

	return nil
}

func runConfig(repo *store.Repo, args []string) error {
	if !repo.IsInitialized() {
		return errors.New("not initialized: run syncmesh init")
	}
	if len(args) < 1 {
		return errors.New("usage: syncmesh config set-token <token> | show")
	}
	sub := args[0]
	switch sub {
	case "set-token":
		if len(args) != 2 {
			return errors.New("usage: syncmesh config set-token <token>")
		}
		cfg, err := repo.LoadConfig()
		if err != nil {
			return err
		}
		cfg.AuthToken = strings.TrimSpace(args[1])
		if err := repo.SaveConfig(cfg); err != nil {
			return err
		}
		fmt.Println("Auth token saved to .sync/config.json")
		return nil
	case "show":
		cfg, err := repo.LoadConfig()
		if err != nil {
			return err
		}
		hasToken := "false"
		if cfg.AuthToken != "" {
			hasToken = "true"
		}
		fmt.Printf("auth_token_set=%s\n", hasToken)
		return nil
	default:
		return errors.New("usage: syncmesh config set-token <token> | show")
	}
}

func runServe(repo *store.Repo, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", ":9000", "listen addr")
	readOnly := fs.Bool("read-only", false, "disable POST /file and POST /delete")
	authTokenFlag := fs.String("auth-token", "", "auth token")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !repo.IsInitialized() {
		return errors.New("not initialized: run syncmesh init")
	}

	authToken, err := resolveAuthToken(repo, *authTokenFlag)
	if err != nil {
		return err
	}

	h := netapi.NewHandler(repo, netapi.ServerOptions{ReadOnly: *readOnly, AuthToken: authToken})
	fmt.Printf("Serving on %s (read-only=%v, auth=%v)\n", *addr, *readOnly, authToken != "")
	return http.ListenAndServe(*addr, h)
}

func runSync(root string, repo *store.Repo, args []string) error {
	if !repo.IsInitialized() {
		return errors.New("not initialized: run syncmesh init")
	}
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "show sync actions without applying")
	peerList := fs.String("peer", "", "comma-separated peer names")
	verbose := fs.Bool("verbose", false, "verbose sync logging")
	authTokenFlag := fs.String("auth-token", "", "auth token")
	if err := fs.Parse(args); err != nil {
		return err
	}

	pf, err := peer.Load(root)
	if err != nil {
		return err
	}

	authToken, err := resolveAuthToken(repo, *authTokenFlag)
	if err != nil {
		return err
	}

	opts := syncer.RunOptions{
		DryRun:    *dryRun,
		Verbose:   *verbose,
		PeerNames: parsePeerFilter(*peerList),
	}
	eng := syncer.New(repo)
	eng.Client.SetAuthToken(authToken)
	summary, err := eng.RunWithOptions(root, pf.Peers, opts)
	if err != nil {
		return err
	}
	if *dryRun {
		printSummary(summary)
		fmt.Println("Dry-run complete")
		return nil
	}
	fmt.Println("Sync complete")
	return nil
}

func runStatus(root string, repo *store.Repo, args []string) error {
	if !repo.IsInitialized() {
		return errors.New("not initialized: run syncmesh init")
	}
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	peerList := fs.String("peer", "", "comma-separated peer names")
	verbose := fs.Bool("verbose", false, "verbose status logging")
	authTokenFlag := fs.String("auth-token", "", "auth token")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pf, err := peer.Load(root)
	if err != nil {
		return err
	}

	authToken, err := resolveAuthToken(repo, *authTokenFlag)
	if err != nil {
		return err
	}

	eng := syncer.New(repo)
	eng.Client.SetAuthToken(authToken)
	summary, err := eng.Status(root, pf.Peers, syncer.RunOptions{
		PeerNames: parsePeerFilter(*peerList),
		Verbose:   *verbose,
	})
	if err != nil {
		return err
	}
	printSummary(summary)
	return nil
}

func resolveAuthToken(repo *store.Repo, cliToken string) (string, error) {
	if t := strings.TrimSpace(cliToken); t != "" {
		return t, nil
	}
	if t := strings.TrimSpace(os.Getenv("SYNCMESH_AUTH_TOKEN")); t != "" {
		return t, nil
	}
	cfg, err := repo.LoadConfig()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(cfg.AuthToken), nil
}

func parsePeerFilter(input string) map[string]struct{} {
	out := map[string]struct{}{}
	if strings.TrimSpace(input) == "" {
		return out
	}
	for _, part := range strings.Split(input, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		out[name] = struct{}{}
	}
	return out
}

func printSummary(summary syncer.Summary) {
	fmt.Printf("Local changes: %d\n", len(summary.LocalChanges))
	for _, ch := range summary.LocalChanges {
		fmt.Printf("  - %s %s\n", ch.Type, ch.Path)
	}

	sort.Slice(summary.PeerPlans, func(i, j int) bool {
		return summary.PeerPlans[i].Peer.Name < summary.PeerPlans[j].Peer.Name
	})
	for _, pp := range summary.PeerPlans {
		fmt.Printf("Peer %s (%s): push=%d pull=%d conflicts=%d\n", pp.Peer.Name, pp.Peer.Addr, len(pp.Push), len(pp.Pull), len(pp.Conflicts))
		for _, c := range pp.Conflicts {
			fmt.Printf("  conflict: %s\n", c.Path)
		}
	}
}
