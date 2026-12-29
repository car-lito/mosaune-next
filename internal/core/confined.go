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

// errUnverified: the mounts could not be read, so nothing is deleted.
var errUnverified = errors.New("Mosaune n’a pas pu vérifier si un autre emplacement est monté dans le dossier de données de cette extension. Par prudence, il n’y efface rien")

// errNoMountTable: this system has no mountinfo (it is not Linux). What is
// checked there is plainFolder.
var errNoMountTable = errors.New("no mountinfo on this system")

// mountTable is replaced by the tests.
var mountTable = readMountTable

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
	if err := e.checkMounts(id); err != nil {
		return err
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
// interrupted write (extension.Secret). The file system decides which names
// are the same: every deletion asks for the declared spelling, so CLE.JSON
// goes where it can be read as cle.json, and stays where it is another file.
func (e *Extensions) eraseSecrets(id string, files []string) error {
	return e.inFolder(id, func(_, own *os.Root) error {
		dir, err := own.Open(".")
		if err != nil {
			return err
		}
		names, err := dir.Readdirnames(-1)
		dir.Close()
		remove := func(name string) {
			if rmErr := own.Remove(name); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				err = rmErr
			}
		}
		for _, s := range files {
			remove(s)
			for _, name := range names {
				if copied, ok := temporaryOf(s, name); ok {
					remove(copied)
				}
			}
		}
		return err
	})
}

// temporaryOf reports whether name is, whatever its case, a temporary copy
// of the file s, and returns it with the declared spelling.
func temporaryOf(s, name string) (string, bool) {
	prefix, suffix := "."+s+"-", ".tmp"
	lower := strings.ToLower(name)
	if !strings.HasPrefix(lower, prefix) || !strings.HasSuffix(lower, suffix) {
		return "", false
	}
	// By character: a lower case may take fewer bytes. s is ASCII.
	r := []rune(name)
	return prefix + string(r[len(prefix):len(r)-len(suffix)]) + suffix, true
}

// eraseEmpty deletes the folder of id if it holds nothing.
func (e *Extensions) eraseEmpty(id string) {
	_ = e.inFolder(id, func(all, own *os.Root) error {
		own.Close()
		return all.Remove(id) // fails, as it should, when it holds something
	})
}

// checkMounts refuses a folder of id with another place mounted on the way
// to it, below the data folder, or anywhere inside it. On Linux, a table
// that cannot be read or understood is refused too.
func (e *Extensions) checkMounts(id string) error {
	table, err := mountTable()
	if errors.Is(err, errNoMountTable) {
		return nil
	}
	if err != nil || !mountsReadable(table) {
		return errUnverified
	}
	data, err := filepath.Abs(e.dataDir)
	if err == nil {
		data, err = filepath.EvalSymlinks(data)
	}
	if err != nil {
		return errUnverified
	}
	folder := filepath.ToSlash(filepath.Join(data, "extensions"))
	if mountedBelow(table, folder, folder+"/"+id) {
		return errElsewhere
	}
	return nil
}

// mountedBelow reports whether the table (proc(5), mountinfo) has a mount
// point at folder, at own, a folder of it, or below own. Case is ignored:
// the folder may be on a file system that ignores it.
func mountedBelow(table, folder, own string) bool {
	folder, own = strings.ToLower(folder), strings.ToLower(own)
	for _, line := range strings.Split(table, "\n") {
		if fields := mountFields(line); fields != nil {
			if point := strings.ToLower(unescapeMount(fields[4])); point == folder || within(point, own) {
				return true
			}
		}
	}
	return false
}
