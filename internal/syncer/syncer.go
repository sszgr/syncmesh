package syncer

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sszgr/syncmesh/internal/diff"
	"github.com/sszgr/syncmesh/internal/model"
	"github.com/sszgr/syncmesh/internal/netapi"
	"github.com/sszgr/syncmesh/internal/peer"
	"github.com/sszgr/syncmesh/internal/scan"
	"github.com/sszgr/syncmesh/internal/state"
	"github.com/sszgr/syncmesh/internal/store"
)

type RunOptions struct {
	DryRun    bool
	Verbose   bool
	PeerNames map[string]struct{}
}

type PeerPlan struct {
	Peer      peer.Peer
	Push      []model.FileEntry
	Pull      []model.FileEntry
	Conflicts []model.Conflict
}

type Summary struct {
	LocalChanges []diff.Change
	PeerPlans    []PeerPlan
}

type Engine struct {
	Repo   *store.Repo
	Client *netapi.Client
	State  *state.Machine
	In     *bufio.Reader
	Out    *os.File
}

func New(repo *store.Repo) *Engine {
	return &Engine{
		Repo:   repo,
		Client: netapi.NewClient(),
		State:  state.NewMachine(),
		In:     bufio.NewReader(os.Stdin),
		Out:    os.Stdout,
	}
}

func (e *Engine) Run(root string, peers []peer.Peer) error {
	_, err := e.RunWithOptions(root, peers, RunOptions{})
	return err
}

func (e *Engine) Status(root string, peers []peer.Peer, opts RunOptions) (Summary, error) {
	opts.DryRun = true
	return e.RunWithOptions(root, peers, opts)
}

func (e *Engine) RunWithOptions(root string, peers []peer.Peer, opts RunOptions) (Summary, error) {
	summary := Summary{}

	selected, err := filterPeers(peers, opts.PeerNames)
	if err != nil {
		return Summary{}, err
	}

	e.State.Set(state.Scanning)
	snapshot, err := scan.Snapshot(root)
	if err != nil {
		return Summary{}, err
	}

	e.State.Set(state.Diffing)
	idx, err := e.Repo.LoadIndex()
	if err != nil {
		return Summary{}, err
	}
	if len(idx.Files) == 0 {
		idx.Files = map[string]model.FileEntry{}
	}

	summary.LocalChanges = diff.Compute(snapshot, idx)

	planningIdx := cloneIndex(idx)
	_ = applyLocalDiff(snapshot, &planningIdx)

	if !opts.DryRun {
		if changed := applyLocalDiff(snapshot, &idx); changed {
			idx.Version++
			if err := e.Repo.SaveIndex(idx); err != nil {
				return Summary{}, err
			}
		}
	} else {
		e.logf(opts.Verbose, "dry-run: local changes=%d", len(summary.LocalChanges))
	}

	for _, p := range selected {
		e.State.Set(state.Diffing)
		remoteIdx, err := e.Client.GetIndex(p.Addr)
		if err != nil {
			return Summary{}, fmt.Errorf("peer %s: %w", p.Name, err)
		}

		localView := planningIdx
		if !opts.DryRun {
			localView = idx
		}
		plan := buildPlan(localView, remoteIdx)
		summary.PeerPlans = append(summary.PeerPlans, PeerPlan{
			Peer:      p,
			Push:      append([]model.FileEntry{}, plan.push...),
			Pull:      append([]model.FileEntry{}, plan.pull...),
			Conflicts: append([]model.Conflict{}, plan.conflicts...),
		})

		e.logf(opts.Verbose, "peer=%s push=%d pull=%d conflicts=%d", p.Name, len(plan.push), len(plan.pull), len(plan.conflicts))

		if opts.DryRun {
			continue
		}

		if len(plan.conflicts) > 0 {
			e.State.Set(state.Conflict)
			if err := e.resolveConflicts(p, &idx, &remoteIdx, plan.conflicts, opts); err != nil {
				return Summary{}, err
			}
			plan = buildPlan(idx, remoteIdx)
		}

		e.State.Set(state.Syncing)
		if err := e.executePlan(p, &idx, plan, opts); err != nil {
			return Summary{}, err
		}
	}

	if !opts.DryRun {
		e.State.Set(state.UpdateIndex)
		if err := e.Repo.SaveIndex(idx); err != nil {
			return Summary{}, err
		}
	}
	e.State.Set(state.Idle)
	return summary, nil
}

func applyLocalDiff(snapshot map[string]model.FileEntry, idx *model.Index) bool {
	changes := diff.Compute(snapshot, *idx)
	if len(changes) == 0 {
		return false
	}
	for _, ch := range changes {
		switch ch.Type {
		case diff.Add:
			entry := ch.Entry
			entry.Version = 1
			if old, ok := idx.Files[ch.Path]; ok {
				entry.Version = old.Version + 1
			}
			idx.Files[ch.Path] = entry
		case diff.Modify:
			old := idx.Files[ch.Path]
			entry := ch.Entry
			entry.Version = old.Version + 1
			idx.Files[ch.Path] = entry
		case diff.Delete:
			old := idx.Files[ch.Path]
			old.Deleted = true
			old.Version++
			idx.Files[ch.Path] = old
		}
	}
	return true
}

type syncPlan struct {
	push      []model.FileEntry
	pull      []model.FileEntry
	conflicts []model.Conflict
}

func buildPlan(local, remote model.Index) syncPlan {
	pathSet := map[string]struct{}{}
	for p := range local.Files {
		pathSet[p] = struct{}{}
	}
	for p := range remote.Files {
		pathSet[p] = struct{}{}
	}

	plan := syncPlan{}
	for p := range pathSet {
		le, lok := local.Files[p]
		re, rok := remote.Files[p]
		if !lok && rok {
			plan.pull = append(plan.pull, re)
			continue
		}
		if lok && !rok {
			plan.push = append(plan.push, le)
			continue
		}

		if isConflict(le, re) {
			plan.conflicts = append(plan.conflicts, model.Conflict{Path: p, Local: le, Remote: re})
			continue
		}

		if le.Version > re.Version {
			plan.push = append(plan.push, le)
			continue
		}
		if re.Version > le.Version {
			plan.pull = append(plan.pull, re)
			continue
		}
	}
	return plan
}

func isConflict(local, remote model.FileEntry) bool {
	return !local.Deleted && !remote.Deleted && local.Hash != remote.Hash
}

func (e *Engine) resolveConflicts(p peer.Peer, local *model.Index, remote *model.Index, conflicts []model.Conflict, opts RunOptions) error {
	for _, c := range conflicts {
		fmt.Fprintln(e.Out, "Conflict detected:")
		fmt.Fprintf(e.Out, "File: %s\n", c.Path)
		fmt.Fprintf(e.Out, "Local:  mtime=%d hash=%s\n", c.Local.MTime, c.Local.Hash)
		fmt.Fprintf(e.Out, "Remote: mtime=%d hash=%s\n", c.Remote.MTime, c.Remote.Hash)
		fmt.Fprintln(e.Out, "Choose:")
		fmt.Fprintln(e.Out, "1. Use local")
		fmt.Fprintln(e.Out, "2. Use remote")
		fmt.Fprintln(e.Out, "3. Keep both (rename remote)")
		fmt.Fprint(e.Out, "Select: ")

		choice, err := e.In.ReadString('\n')
		if err != nil {
			return err
		}
		choice = strings.TrimSpace(choice)

		switch choice {
		case "1":
			if err := e.pushOne(p, local, c.Local); err != nil {
				return err
			}
			remote.Files[c.Path] = c.Local
			e.logf(opts.Verbose, "conflict %s resolved with local", c.Path)
		case "2":
			if err := e.pullOne(p, local, c.Remote); err != nil {
				return err
			}
			e.logf(opts.Verbose, "conflict %s resolved with remote", c.Path)
		case "3":
			if err := e.keepBoth(p, local, c); err != nil {
				return err
			}
			remote.Files[c.Path] = c.Local
			e.logf(opts.Verbose, "conflict %s resolved with keep-both", c.Path)
		default:
			return fmt.Errorf("invalid conflict choice: %s", choice)
		}
	}
	return nil
}

func (e *Engine) keepBoth(p peer.Peer, local *model.Index, c model.Conflict) error {
	// Pull remote content into a new local path, then publish local version as winner.
	data, err := e.Client.GetFile(p.Addr, c.Path)
	if err != nil {
		return err
	}
	renamePath := uniqueRemoteName(c.Path, p.Name)
	if err := e.Repo.WriteFile(renamePath, data); err != nil {
		return err
	}
	remoteRenamed := c.Remote
	remoteRenamed.Path = renamePath
	remoteRenamed.Version = nextVersion(local.Files[renamePath])
	local.Files[renamePath] = remoteRenamed
	local.Version++
	if err := e.Repo.SaveIndex(*local); err != nil {
		return err
	}

	if err := e.Client.PostFile(p.Addr, renamePath, remoteRenamed, data); err != nil {
		return err
	}
	if err := e.pushOne(p, local, c.Local); err != nil {
		return err
	}
	return nil
}

func uniqueRemoteName(path, peerName string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	return fmt.Sprintf("%s.remote_%s%s", base, sanitize(peerName), ext)
}

func sanitize(name string) string {
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.ReplaceAll(name, " ", "_")
	if name == "" {
		return "peer"
	}
	return name
}

func nextVersion(old model.FileEntry) int64 {
	if old.Version == 0 {
		return 1
	}
	return old.Version + 1
}

func (e *Engine) executePlan(p peer.Peer, idx *model.Index, plan syncPlan, opts RunOptions) error {
	for _, entry := range plan.pull {
		if err := e.pullOne(p, idx, entry); err != nil {
			return err
		}
		e.logf(opts.Verbose, "pulled %s from %s", entry.Path, p.Name)
	}
	for _, entry := range plan.push {
		if err := e.pushOne(p, idx, entry); err != nil {
			return err
		}
		e.logf(opts.Verbose, "pushed %s to %s", entry.Path, p.Name)
	}
	return nil
}

func (e *Engine) pullOne(p peer.Peer, idx *model.Index, entry model.FileEntry) error {
	if entry.Deleted {
		if err := e.Repo.DeleteFile(entry.Path); err != nil {
			return err
		}
		old := idx.Files[entry.Path]
		old.Path = entry.Path
		old.Deleted = true
		old.Version = max(old.Version+1, entry.Version)
		idx.Files[entry.Path] = old
		idx.Version++
		return e.Repo.SaveIndex(*idx)
	}

	data, err := e.Client.GetFile(p.Addr, entry.Path)
	if err != nil {
		return err
	}
	if err := e.Repo.WriteFile(entry.Path, data); err != nil {
		return err
	}
	idx.Files[entry.Path] = entry
	idx.Version++
	return e.Repo.SaveIndex(*idx)
}

func (e *Engine) pushOne(p peer.Peer, idx *model.Index, entry model.FileEntry) error {
	if entry.Deleted {
		return e.Client.PostDelete(p.Addr, entry.Path, entry)
	}
	data, _, err := e.Repo.ReadFile(entry.Path)
	if err != nil {
		return err
	}
	return e.Client.PostFile(p.Addr, entry.Path, entry, data)
}

func (e *Engine) logf(enabled bool, format string, args ...any) {
	if !enabled {
		return
	}
	fmt.Fprintf(e.Out, "[sync] "+format+"\n", args...)
}

func filterPeers(peers []peer.Peer, allow map[string]struct{}) ([]peer.Peer, error) {
	if len(allow) == 0 {
		return peers, nil
	}
	out := make([]peer.Peer, 0, len(peers))
	for _, p := range peers {
		if _, ok := allow[p.Name]; ok {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no peers matched filter")
	}
	return out, nil
}

func cloneIndex(idx model.Index) model.Index {
	out := model.Index{
		NodeID:  idx.NodeID,
		Version: idx.Version,
		Files:   make(map[string]model.FileEntry, len(idx.Files)),
	}
	for k, v := range idx.Files {
		out.Files[k] = v
	}
	return out
}

func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
