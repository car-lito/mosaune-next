package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Everything the kernel deletes for an extension goes through this file. It
// deletes only inside <data>/extensions/<id>, reached folder by folder
// without following a link (os.Root, and a check that what was opened is
// what was looked at). A link, or another place mounted there by the owner,
// is refused: nothing says that its content belongs to Mosaune.

// errElsewhere: the folder is, or holds, another place.
var errElsewhere = errors.New("le dossier de données de cette extension mène à un autre emplacement (lien ou montage). Mosaune n’y efface rien : remettez un dossier ordinaire à sa place, puis recommencez")

// removeAll is replaced by the tests to fail as a disk does.
var removeAll = (*os.Root).RemoveAll

// plainFolder opens the folder name of parent, itself and not what a link
// leads to. An absent folder is os.ErrNotExist.
func plainFolder(parent *os.Root, name string) (*os.Root, error) {
	seen, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !seen.IsDir() {
		return nil, errElsewhere
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	// Replaced by a link in between, it would be another folder.
	if opened, err := dir.Stat("."); err != nil || !os.SameFile(seen, opened) {
		dir.Close()
		return nil, errElsewhere
	}
	return dir, nil
}

// inFolder calls do with the folder of the extensions and the one of id,
// both checked. Nothing to do, and no error, when there is none.
func (e *Extensions) inFolder(id string, do func(all, own *os.Root) error) error {
	data, err := os.OpenRoot(e.dataDir)
	if err != nil {
		return err
	}
	defer data.Close()
	all, err := plainFolder(data, "extensions")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer all.Close()
	own, err := plainFolder(all, id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer own.Close()
	if e.mountedIn(id) {
		return errElsewhere
	}
	return do(all, own)
}

// confined reports whether the folder of id can be deleted from: the check
// made before a removal is recorded, and again by each deletion.
func (e *Extensions) confined(id string) error {
	return e.inFolder(id, func(_, _ *os.Root) error { return nil })
}

// eraseFolder deletes the folder of id. Links inside are deleted, never
// followed.
func (e *Extensions) eraseFolder(id string) error {
	return e.inFolder(id, func(all, own *os.Root) error {
		own.Close() // Windows does not delete an open folder.
		return removeAll(all, id)
	})
}

// eraseSecrets deletes the files named, and the copies left by an
// interrupted write (extension.Secret).
func (e *Extensions) eraseSecrets(id string, files []string) error {
	return e.inFolder(id, func(_, own *os.Root) error {
		dir, err := own.Open(".")
		if err != nil {
			return err
		}
		names, err := dir.Readdirnames(-1)
		dir.Close()
		for _, name := range names {
			for _, s := range files {
				if name == s || strings.HasPrefix(name, "."+s+"-") && strings.HasSuffix(name, ".tmp") {
					if rmErr := own.Remove(name); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
						err = rmErr
					}
				}
			}
		}
		return err
	})
}

// eraseEmpty deletes the folder of id if it holds nothing.
func (e *Extensions) eraseEmpty(id string) {
	_ = e.inFolder(id, func(all, own *os.Root) error {
		own.Close()
		return all.Remove(id) // fails, as it should, when it holds something
	})
}

// mountedIn reports whether another place is mounted on the way to the
// folder of id, below the data folder, or anywhere inside it.
func (e *Extensions) mountedIn(id string) bool {
	table := mountTable()
	if table == "" {
		return false
	}
	data, err := filepath.Abs(e.dataDir)
	if err == nil {
		data, err = filepath.EvalSymlinks(data)
	}
	return err != nil || mountedBelow(table, data+"/extensions", data+"/extensions/"+id)
}

// mountedBelow reports whether the table (proc(5), mountinfo) has a mount
// point at folder, at own, a folder of it, or below own.
func mountedBelow(table, folder, own string) bool {
	for _, line := range strings.Split(table, "\n") {
		if fields := strings.Fields(line); len(fields) >= 6 {
			if point := unescapeMount(fields[4]); point == folder || within(point, own) {
				return true
			}
		}
	}
	return false
}
