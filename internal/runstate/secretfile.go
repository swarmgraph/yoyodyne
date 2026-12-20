package runstate

// Where the dashboard's tokens are kept.
//
// Every token the product's dashboard checks — the one it generates and
// publishes, the shared one a person stores in a file, and each person's own —
// is a credential that opens a harness service, so it lives in the dashboard's
// own folder under the harness's services folder and nowhere else. Every
// session the harness starts is refused that folder, whatever its role
// (docs/decisions/developer-runs-and-local-services.md, point 1). The product's
// own state directory is not such a place: every session can read it.
//
// Earlier builds kept the two file-stored tokens in the product's state
// directory. A token found there is moved into the services folder the next
// time it is read or would be created, so the person whose browser holds it
// goes on signing in with it and is asked for nothing.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// dashboardSecretsPrefix names the dashboard's folder in the services folder,
// with the product after it: a machine running several harnesses has several
// dashboards, and each keeps its tokens apart.
const dashboardSecretsPrefix = "dashboard-"

// DashboardSecretsFolder is the folder under the harness's services folder that
// holds every token the product's dashboard checks.
func DashboardSecretsFolder(stateRoot string, productID domain.ProductID) string {
	return filepath.Join(filepath.Clean(stateRoot), execution.ServicesDirectoryName, dashboardSecretsPrefix+string(productID))
}

// LegacyDashboardSecret is where an earlier build kept a file-stored dashboard
// token named name: the product's own state directory, which every session can
// read. It is named so the move out of it, and `yoyo doctor`, look in one place.
func LegacyDashboardSecret(stateRoot string, productID domain.ProductID, name string) string {
	return filepath.Join(home.ProductDirectory(stateRoot, string(productID)), name)
}

// SecretsDirectory is the dashboard's folder under the services folder, for a
// message to name.
func (s *DashboardStore) SecretsDirectory() string {
	return DashboardSecretsFolder(s.stateRoot, s.productID)
}

// SecretPath is one token's file in that folder. It is the path and never the
// value.
func (s *DashboardStore) SecretPath(name string) string {
	return filepath.Join(s.SecretsDirectory(), name)
}

func (s *DashboardStore) secretsWithin() []string {
	services := execution.ServicesDirectoryName
	return []string{services, filepath.Join(services, dashboardSecretsPrefix+string(s.productID))}
}

// openSecrets pins the dashboard's folder under the services folder, creating
// both with mode 0700 where they are not there, and refuses either where it is
// a link, is not a directory, belongs to another user, or is readable by
// anybody but its owner, leaving it as it is.
func (s *DashboardStore) openSecrets() (*repowrite.PinnedRoot, error) {
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	within := s.secretsWithin()
	for _, folder := range within {
		info, err := root.Lstat(folder)
		if errors.Is(err, fs.ErrNotExist) {
			if err := root.MakeDirectory(folder, 0o700); err != nil {
				return nil, fmt.Errorf("create %s: %w", filepath.Join(s.stateRoot, folder), err)
			}
			info, err = root.Lstat(folder)
		}
		if err != nil {
			return nil, fmt.Errorf("look at %s: %w", filepath.Join(s.stateRoot, folder), err)
		}
		if err := s.safe(info, true); err != nil {
			return nil, fmt.Errorf("the folder %s %w", filepath.Join(s.stateRoot, folder), err)
		}
	}
	return root.OpenDirectory(within[len(within)-1])
}

// existingSecrets pins the dashboard's folder under the services folder for a
// reading, which creates nothing: a folder that is not there is
// fs.ErrNotExist, and one that is there is held to the checks a write is.
func (s *DashboardStore) existingSecrets() (*repowrite.PinnedRoot, error) {
	for _, folder := range s.secretsWithin() {
		path := filepath.Join(s.stateRoot, folder)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if err := s.safe(info, true); err != nil {
			return nil, fmt.Errorf("the folder %s %w", path, err)
		}
	}
	parent, err := repowrite.OpenPinnedRoot(filepath.Dir(s.SecretsDirectory()))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.OpenDirectory(filepath.Base(s.SecretsDirectory()))
}

func validSecretName(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return errors.New("a dashboard token's file is named by one file name, with no directory in it")
	}
	return nil
}

// MoveSecret moves a file-stored token an earlier build kept in the product's
// state directory into the dashboard's folder under the services folder, and
// reports whether it moved one. Nothing is moved where there is nothing there,
// or where the services folder already holds a file under that name, which is
// the one read; the old file is then left as it is. An old file that is a
// link, is not a regular file, is another user's, or is readable beyond its
// owner is refused and left as it is, never moved or repaired. The token is
// written to its new place before the old file is removed, so a stop between
// the two leaves it readable in both rather than in neither.
func (s *DashboardStore) MoveSecret(name string) (bool, error) {
	if err := validSecretName(name); err != nil {
		return false, err
	}
	legacy := LegacyDashboardSecret(s.stateRoot, s.productID, name)
	if _, err := os.Lstat(legacy); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	root, err := pinStateRoot(s.stateRoot, s.anchor)
	if err != nil {
		return false, err
	}
	defer root.Close()
	product, err := root.OpenDirectory(filepath.FromSlash(home.ProductDirectoryWithin(s.stateRoot, string(s.productID))))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open the product's state directory to move %s out of it: %w", legacy, err)
	}
	defer product.Close()
	info, err := product.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at %s: %w", legacy, err)
	}
	if err := s.safe(info, false); err != nil {
		return false, fmt.Errorf("the token file %s, kept where every session the harness starts can read it, %w; move it into %s by hand", legacy, err, s.SecretsDirectory())
	}
	content, err := product.ReadFile(name)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", legacy, err)
	}
	secrets, err := s.openSecrets()
	if err != nil {
		return false, err
	}
	defer secrets.Close()
	// CreateFile publishes by a hard link, which refuses a name already taken,
	// so a token already in the services folder is never replaced.
	if err := secrets.CreateFile(name, content, 0o600); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return false, nil
		}
		return false, fmt.Errorf("move %s into %s: %w", legacy, s.SecretsDirectory(), err)
	}
	if err := secrets.Sync(); err != nil {
		return false, fmt.Errorf("flush %s: %w", s.SecretsDirectory(), err)
	}
	if err := product.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return true, fmt.Errorf("%s was moved into %s and could not be removed from where it was: %w", legacy, s.SecretsDirectory(), err)
	}
	return true, product.Sync()
}

// CreateSecret creates the file-stored token named name in the dashboard's
// folder under the services folder, holding content, readable and writable by
// the user the harness runs as alone. A token an earlier build kept in the
// product's state directory is moved there first (MoveSecret). A file already
// there under that name is left exactly as it is, whatever it holds, and
// reported as not created: this makes a token that is missing and never
// replaces or rotates one somebody is using. It returns where the file is
// either way.
func (s *DashboardStore) CreateSecret(name string, content []byte) (string, bool, error) {
	if err := validSecretName(name); err != nil {
		return "", false, err
	}
	path := s.SecretPath(name)
	if _, err := s.MoveSecret(name); err != nil {
		return path, false, err
	}
	secrets, err := s.openSecrets()
	if err != nil {
		return path, false, err
	}
	defer secrets.Close()
	if err := secrets.CreateFile(name, content, 0o600); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return path, false, nil
		}
		return path, false, err
	}
	return path, true, nil
}
