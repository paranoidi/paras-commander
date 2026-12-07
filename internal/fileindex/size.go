package fileindex

import (
	"context"
	"io/fs"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// subtreeQuery totals the indexed files and bytes under a dir and its descendants; a NULL dir
// id is the index root (every top-level dir).
const subtreeQuery = `WITH RECURSIVE t(id) AS (
  SELECT id FROM dir WHERE id IS ?1 OR (?1 IS NULL AND parent_id IS NULL)
  UNION ALL SELECT d.id FROM dir d JOIN t ON d.parent_id = t.id)
SELECT COUNT(i.id), COALESCE(SUM(i.size), 0) FROM t
LEFT JOIN instance i ON i.dir_id = t.id`

// SubtreeSize is the disk-usage total of a fileindex:// path, read from the index without
// touching the disk (diskusage.SubtreeSizer): an indexed directory's files and bytes, or an
// indexed file's size and 1. A path the index does not hold is fs.ErrNotExist. In a tag view the
// list of a flat view and a directory of a structure view that is not tagged itself nor inside a
// tagged one total their matches only.
func (x *Index) SubtreeSize(ctx context.Context, raw string) (bytes, files int64, err error) {
	loc, err := pathloc.Parse(raw)
	if err != nil {
		return 0, 0, err
	}
	host, err := pathloc.IndexHostPath(loc)
	if err != nil {
		return 0, 0, err
	}
	d, err := x.DB()
	if err != nil {
		return 0, 0, err
	}
	q, inView := loc.TagQuery()
	if inView && loc.IsTagList() {
		ms, err := x.matches(ctx, q)
		if err != nil {
			return 0, 0, err
		}
		return ms.totals(ctx, d, "/")
	}
	id, isDir, err := db.DirByPath(d, host)
	if err != nil {
		return 0, 0, err
	}
	if isDir && inView && q.FiltersRows() {
		ms, err := x.matches(ctx, q)
		if err != nil {
			return 0, 0, err
		}
		if !ms.covered(host) {
			if q.Group && id != nil { // a grouped row holds its own matching files only
				for _, f := range ms.files[*id] {
					bytes += f.Size
				}
				return bytes, int64(len(ms.files[*id])), nil
			}
			return ms.totals(ctx, d, host)
		}
	}
	if isDir {
		err = d.QueryRowContext(ctx, subtreeQuery, id).Scan(&files, &bytes)
		return bytes, files, err
	}
	rec, found, err := d.FileInfo(host)
	if err != nil {
		return 0, 0, err
	}
	if !found {
		return 0, 0, fs.ErrNotExist
	}
	return rec.Size, 1, nil
}

// changed tells OnChange that what the index holds changed, anywhere.
func (x *Index) changed() { x.changedIn(nil) }

// changedIn tells OnChange that the listings of dirs changed; nil means anything may have.
func (x *Index) changedIn(dirs []string) { x.changedThen(dirs, nil) }

// changedThen is changedIn with OnChange's shown; without OnChange, shown runs at once.
func (x *Index) changedThen(dirs []string, shown func()) {
	if x != nil && x.OnChange != nil {
		x.OnChange(dirs, shown)
	} else if shown != nil {
		shown()
	}
}
