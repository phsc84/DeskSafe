package folderrun

import "time"

func (r *run) started(rel string) {
	r.p.Current = rel
	r.report()
}

func (r *run) finished(row *Row) {
	r.worked++
	r.count(row)
	r.p.EtaMs = eta(time.Since(r.start), r.worked, r.pending)
	r.report()
}

func (r *run) report() {
	if r.progress != nil {
		r.progress(r.p)
	}
}

func (r *run) count(row *Row) {
	r.p.Done++
	switch row.Outcome {
	case Converted:
		r.p.Converted++
		r.p.Before += row.Before
		r.p.After += row.After
	case Skipped:
		r.p.Skipped++
	case Failed:
		r.p.Failed++
	}
	switch row.Original {
	case Recycled:
		r.p.Recycled++
	case Deleted:
		r.p.DeletedPermanently++
	case Moved:
		r.p.Moved++
	case Kept:
		r.p.Kept++
	}
}

// eta is the estimated time left in ms, from the average so far; 0 before 5
// files or 10 s (FR-15).
func eta(elapsed time.Duration, done, total int) int64 {
	if done == 0 || (done < 5 && elapsed < 10*time.Second) {
		return 0
	}
	return (elapsed * time.Duration(total-done) / time.Duration(done)).Milliseconds()
}
