package kit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	slugSepRe  = regexp.MustCompile(`[^a-z0-9]+`)
	frontKeyRe = regexp.MustCompile(`(?m)^(id|title|created):.*$`)
)

// Slug turns a title into a filename fragment: "Shorten URLs" -> "shorten-urls".
func Slug(title string) string {
	s := slugSepRe.ReplaceAllString(strings.ToLower(title), "-")
	return strings.Trim(s, "-")
}

// NextID is one past the highest feature ID in use.
//
// Where the search for a free ID starts, not what it answers: disk records the docs
// that exist rather than the numbers that have been handed out, so a deleted doc's
// number is free here and reserveID is what refuses to hand it out twice.
//
// Taking the highest rather than filling a gap keeps IDs stable: reusing the
// number of a dropped feature would make old commits and branches cite the
// wrong doc.
func NextID(r *Repo) string {
	highest := 0
	for _, f := range r.Features {
		for _, candidate := range []string{f.ID, f.FilenamePrefix()} {
			if n, err := strconv.Atoi(candidate); err == nil && n > highest {
				highest = n
			}
		}
	}
	return fmt.Sprintf("%04d", highest+1)
}

// Drafted is a feature doc that was written, and the ID it was written under.
type Drafted struct {
	Path   string
	ID     string
	Remote string // "" when the project has no remote and nothing reserved the ID
}

// idRef is where a handed-out ID is recorded. Under neither refs/heads nor refs/tags,
// so nothing that lists branches or tags ever shows one, and `kit next` and `kit audit`
// go on reading the docs — a stale reservation cannot make the board wrong.
func idRef(id string) string { return "refs/kit/ids/" + id }

// Reservation is an id the remote has handed out, and what its record says it was for.
type Reservation struct {
	tip   string
	ID    string
	Title string    // "" for one made before a reservation recorded anything
	When  time.Time // zero for the same reason
	// Retired is why the id was dropped without a doc. A retired reservation stays on the
	// remote, so the number is never handed out again and the record keeps its title.
	Retired string
}

// retiredTrailer marks a reservation whose id was dropped; the reason follows it.
const retiredTrailer = "Dropped: "

// Reservations lists every id the remote has handed out, and whether that list came from
// the remote rather than from a past fetch.
//
// One fetch mirrors refs/kit/ids/* into the same namespace here, because `ls-remote`
// answers with SHAs and the title and date are in the object. Every read after it is
// local. `--prune` is what makes an id released elsewhere disappear here too, rather than
// linger as a reservation the remote no longer has.
func (r *Repo) Reservations() ([]Reservation, bool) {
	if !r.reservationsAsked {
		r.StartReservations()
		r.reservationsAsked = true
		r.reservationsFresh = <-r.reservationsPending
		r.reservations = r.readReservations()
	}
	return r.reservations, r.reservationsFresh
}

// StartReservations begins the reservation fetch without waiting for it, so a caller that
// will need it overlaps it with the branch listing instead of following it. Two round
// trips one after the other were half of online `audit`'s wall time.
func (r *Repo) StartReservations() {
	if r.reservationsPending != nil {
		return
	}
	r.reservationsPending = make(chan bool, 1)
	remote, err := pickRemote(r)
	if r.Offline || err != nil || remote == "" {
		r.reservationsPending <- false
		return
	}
	go func() { r.reservationsPending <- r.fetchReservationsFrom(remote) }()
}

// fetchReservations brings the namespace up to date, reporting whether it managed to.
// Nothing to ask means false rather than an error: no remote, `--offline`, and a remote
// that did not answer are all "this list may be stale", which is the caller's decision
// to make.
//
// It touches no memo, so it is safe on a goroutine of its own.
func (r *Repo) fetchReservationsFrom(remote string) bool {
	// A read: no gc or maintenance started behind the command that asked.
	_, fetchErr := r.gitRun("-c", "maintenance.auto=false", "-c", "gc.auto=0",
		"fetch", "--prune", remote, "+"+idRef("*")+":"+idRef("*"))
	return fetchErr == nil
}

// readReservations reads the mirrored namespace. A ref pointing at the empty tree — every
// reservation made before they recorded anything, and every one BackfillIDs writes —
// carries no date and no subject, and answers the zero value for both.
func (r *Repo) readReservations() []Reservation {
	const sep, end = "\x1f", "\x1e"
	format := "%(refname)" + sep + "%(committerdate:unix)" + sep + "%(contents:subject)" + sep + "%(objectname)" + sep + "%(contents:body)" + end
	var out []Reservation
	for _, record := range strings.Split(r.git("for-each-ref", "--format="+format, idRef("")), end) {
		fields := strings.Split(strings.TrimSpace(record), sep)
		if len(fields) != 5 {
			continue
		}
		id := strings.TrimPrefix(fields[0], idRef(""))
		if id == "" {
			continue
		}
		held := Reservation{ID: id, tip: fields[3],
			Title: strings.TrimSpace(strings.TrimPrefix(fields[2], id+" "))}
		if secs, err := strconv.ParseInt(fields[1], 10, 64); err == nil && secs > 0 {
			held.When = time.Unix(secs, 0).UTC()
		}
		for _, line := range strings.Split(fields[4], "\n") {
			if why, ok := strings.CutPrefix(strings.TrimSpace(line), retiredTrailer); ok {
				held.Retired = strings.TrimSpace(why)
			}
		}
		out = append(out, held)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// reserveCommit is what a reservation points at: an empty tree under a message naming
// the id and the title it was handed out for.
//
// The ref used to point at the empty tree itself, which recorded nothing — so a number
// handed out for a draft that was then cut left a reservation nobody could account for,
// and four went that way before anything noticed. A commit carries the title, the date
// and the drafter at no cost to the compare-and-swap: two reservations of one id differ
// now where they used to be identical, so a loser reads `!` where it read `=`, and both
// are the same answer — the number is gone.
//
// One line, because `git log` shows a reservation as a subject and nothing here has a
// second thing to say.
func (r *Repo) reserveCommit(tree, id, title string) (string, error) {
	out, err := r.gitRun("commit-tree", tree, "-m", id+" "+title)
	if err != nil {
		return "", fmt.Errorf("%w\nA reservation records who drafted it, so this needs "+
			"user.name and user.email set", err)
	}
	sha := strings.TrimSpace(out)
	if sha == "" {
		return "", fmt.Errorf("git commit-tree named no object for the reservation")
	}
	return sha, nil
}

// reserveAttempts bounds the walk up the range when the pushes keep losing. Each loss
// is another drafter holding that number, so a run of them is contention and not a
// fault — but a remote refusing every ref under refs/kit/ for a reason of its own loses
// the same way, and unbounded it would walk the whole ID space rather than say so.
const reserveAttempts = 20

// reserveID takes an ID by creating its ref on the remote, and answers the one it got.
//
// The push is the reservation and it is the only part of this that is atomic: a ref
// update is a compare-and-swap against the value the server advertised, so of any number
// of simultaneous drafters exactly one creates a given ref. NextID only says where to
// start; every number it offers is tried on the remote until one is free.
//
// The flag is read rather than the exit code, because the two disagree over a ref that
// is already there — which is what pushFlag exists for.
func reserveID(r *Repo, remote, title string) (string, error) {
	tree, err := r.emptyTree()
	if err != nil {
		return "", err
	}
	start, err := strconv.Atoi(NextID(r))
	if err != nil {
		return "", err
	}
	for n := start; n < start+reserveAttempts; n++ {
		id := fmt.Sprintf("%04d", n)
		ref := idRef(id)
		object, err := r.reserveCommit(tree, id, title)
		if err != nil {
			return "", err
		}
		out, pushErr := r.gitRun("push", "--porcelain",
			"--force-with-lease="+ref+":", remote, object+":"+ref)
		switch flag := pushFlag(out, ref); {
		case flag == pushCreated:
			return id, nil
		// Anything else the remote said about this ref means the ID is gone: "!" for a
		// ref holding something else, "=" for the empty tree a reservation pointed at
		// before this recorded anything. Both are somebody's number, and the next one
		// is tried.
		case flag != "":
			continue
		// The push said nothing about our ref, so nothing is known about who holds it.
		// This must never be read as a lost race: walking on would hand out a number the
		// remote may already have, which is the collision this exists to remove.
		case pushErr != nil:
			return "", pushErr
		default:
			return "", fmt.Errorf("git push reported nothing about %s:\n%s", ref, out)
		}
	}
	return "", fmt.Errorf("%s already holds every id from %04d to %04d — that is %d drafts "+
		"in flight, or a remote refusing refs under %s",
		remote, start, start+reserveAttempts-1, reserveAttempts, idRef(""))
}

// BackfillIDs reserves the IDs a project's docs already hold, and answers how many were
// not reserved already.
//
// Every doc written before reservations existed holds a number nothing recorded, so
// deleting the highest of them would hand it out again. This is what closes that, and it
// is why nothing reports an unreserved ID as a finding: there would be no board on which
// that finding was not fired by every doc.
//
// One push for all of them, and re-running it is free — a reservation already there
// answers "up to date". A project with no remote, or with no doc holding a feature
// ID, asks the network nothing.
func BackfillIDs(r *Repo) (int, error) {
	remote, err := pickRemote(r)
	if err != nil || remote == "" {
		return 0, err
	}
	ids := heldIDs(r)
	if len(ids) == 0 {
		return 0, nil
	}
	tree, err := r.emptyTree()
	if err != nil {
		return 0, err
	}
	args := []string{"push", "--porcelain", remote}
	for _, id := range ids {
		args = append(args, tree+":"+idRef(id))
	}
	out, pushErr := r.gitRun(args...)

	created, answered := 0, 0
	for _, id := range ids {
		switch pushFlag(out, idRef(id)) {
		case pushCreated:
			created, answered = created+1, answered+1
		case "":
		default:
			answered++
		}
	}
	// A push that said nothing about any of these refs never reached the remote. One
	// that answered for some of them ran, and a ref already holding something is a
	// reservation rather than a failure — that is the state this leaves behind itself.
	if answered == 0 {
		if pushErr != nil {
			return 0, pushErr
		}
		return 0, fmt.Errorf("git push reported nothing about %s*:\n%s", idRef(""), out)
	}
	return created, nil
}

// heldIDs are the numbers of four or more digits a project's docs already hold, from the frontmatter
// and from the filename both — the two halves NextID counts, because a doc whose halves
// disagree has taken both numbers out of circulation.
func heldIDs(r *Repo) []string {
	seen := map[string]bool{}
	var ids []string
	for _, f := range r.Features {
		for _, candidate := range []string{f.ID, f.FilenamePrefix()} {
			if n, err := strconv.Atoi(candidate); err != nil || n <= 0 || len(candidate) < 4 {
				continue
			}
			if !seen[candidate] {
				seen[candidate] = true
				ids = append(ids, candidate)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

// NewFeature writes a feature doc from the template with its ID, title, and
// created date filled in.
//
// The ID is reserved on the remote before the doc is written, so two agents drafting at
// once are never handed the same number and a doc's number is not freed by deleting it.
// A project with no remote has nothing to compare and swap against and falls back to the
// disk scan, which the caller says out loud rather than degrading quietly.
//
// It fails rather than overwrites, so two agents racing on the same ID get an
// error instead of one silently losing its work.
//
// today is passed in rather than read here, the same way Audit takes it, so a test
// can assert the date a doc gets instead of guessing at the one the clock produced.
func NewFeature(templates fs.FS, r *Repo, title string, today time.Time) (*Drafted, error) {
	if strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("a title is required")
	}
	if !SingleLine(title) {
		return nil, fmt.Errorf("a title is one line with no control characters")
	}
	slug := Slug(title)
	if slug == "" {
		return nil, fmt.Errorf("title %q has no usable characters", title)
	}
	if r.FeaturesDir == "" {
		return nil, fmt.Errorf("not set up yet — run: kit init %s", r.Root)
	}

	// A branch whose name cites a id (four or more digits) is a claim on that feature, wherever in
	// the name it sits, and a plan round drafted on one claims a feature it has nothing
	// to do with: `plan/fold-in-0002-fix` made the board report 0002 as taken while
	// `audit` exited 0 saying the docs and the repo agreed. Refused here rather than by
	// narrowing what counts as a claim, which would have made the guarantee smaller.
	//
	// A feature's own claim branch is exempt: that is the claim the kit made, and work
	// discovered mid-build has to be writable down where it was found.
	if held := r.ForeignClaim(); held != "" {
		return nil, fmt.Errorf("this checkout is on %s, whose name cites %s — a branch "+
			"citing an id claims that feature, so a doc drafted here would claim it too\n"+
			"start the round from an updated trunk checkout: kit start --plan \"<round>\", with no "+
			"id (four or more digits) anywhere in the name", r.HeadBranch(), held)
	}

	raw, err := fs.ReadFile(templates, "templates/features-TEMPLATE.md")
	if err != nil {
		return nil, err
	}

	remote, err := pickRemote(r)
	if err != nil {
		return nil, err
	}
	id := NextID(r)
	if remote != "" {
		if id, err = reserveID(r, remote, title); err != nil {
			return nil, err
		}
	}

	filled := frontKeyRe.ReplaceAllStringFunc(Normalise(string(raw)), func(line string) string {
		switch {
		case strings.HasPrefix(line, "id:"):
			return "id: " + id
		case strings.HasPrefix(line, "title:"):
			return "title: " + title
		default:
			return "created: " + today.UTC().Format(DateLayout)
		}
	})

	path := filepath.Join(r.FeaturesDir, id+"-"+slug+".md")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := file.WriteString(filled); err != nil {
		_ = file.Close()
		return nil, err
	}
	// Close is reported, not deferred and dropped: a write can fail on flush, and
	// swallowing that would have `kit new` announce a doc it only half wrote.
	if err := file.Close(); err != nil {
		return nil, err
	}
	return &Drafted{Path: path, ID: id, Remote: remote}, nil
}
