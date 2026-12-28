package agentclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var profilePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)

type Profile struct {
	Origin      string `json:"origin"`
	Token       string `json:"token"`
	WorkspaceID string `json:"workspace_id"`
}

type Store struct{ Dir string }

func UserStore() (Store, error) {
	if dir := os.Getenv("PLANEE_AGENT_CONFIG_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			return Store{}, errors.New("PLANEE_AGENT_CONFIG_DIR must be an absolute path")
		}
		return Store{Dir: dir}, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return Store{}, err
	}
	return Store{Dir: filepath.Join(dir, "planee-agent")}, nil
}

func (s Store) profilePath(name string) (string, error) {
	if !profilePattern.MatchString(name) {
		return "", errors.New("profile names must contain 1 to 40 letters, digits, dashes or underscores")
	}
	return filepath.Join(s.Dir, "profiles", name+".json"), nil
}

func (s Store) LoadProfile(name string) (Profile, error) {
	path, err := s.profilePath(name)
	if err != nil {
		return Profile{}, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Profile{}, fmt.Errorf("Planee profile %q is missing; run planee-agent configure", name)
	}
	if err != nil {
		return Profile{}, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return Profile{}, errors.New("Planee profile must be a private file with mode 0600")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, err
	}
	var profile Profile
	if err := json.Unmarshal(data, &profile); err != nil {
		return Profile{}, errors.New("invalid Planee profile; run planee-agent configure")
	}
	if _, err := validateOrigin(profile.Origin); err != nil {
		return Profile{}, err
	}
	if !idPattern.MatchString(profile.WorkspaceID) || !tokenPattern.MatchString(profile.Token) {
		return Profile{}, errors.New("invalid Planee profile; run planee-agent configure")
	}
	return profile, nil
}

func (s Store) Configure(ctx context.Context, name, origin, token string) error {
	path, err := s.profilePath(name)
	if err != nil {
		return err
	}
	origin, err = validateOrigin(origin)
	if err != nil {
		return err
	}
	// Windows PowerShell can put a byte order mark before piped text.
	token = strings.TrimSpace(strings.TrimPrefix(token, "\ufeff"))
	if !tokenPattern.MatchString(token) {
		return errors.New("enter a Planee agent token issued from Workspace Settings")
	}
	profile := Profile{Origin: origin, Token: token}
	identity, err := New(profile).Identity(ctx)
	if err != nil {
		return err
	}
	if !idPattern.MatchString(identity.WorkspaceID) {
		return errors.New("Planee returned an invalid workspace ID")
	}
	profile.WorkspaceID = identity.WorkspaceID
	data, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	return writePrivate(path, data)
}

func writePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".planee-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (s Store) bindingPath(ctx context.Context, profile Profile, checkout string) (string, error) {
	if !filepath.IsAbs(checkout) {
		return "", errors.New("provide the absolute path to the current Git checkout")
	}
	command := exec.CommandContext(ctx, "git", "-C", checkout, "rev-parse", "--path-format=absolute", "--git-common-dir")
	// Use the selected checkout even when the caller inherited another Git context.
	command.Env = make([]string, 0)
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GIT_") {
			command.Env = append(command.Env, value)
		}
	}
	out, err := command.Output()
	if err != nil {
		return "", errors.New("could not find the Git repository for this path")
	}
	commonDir, err := filepath.EvalSymlinks(strings.TrimRight(string(out), "\r\n"))
	if err != nil || !filepath.IsAbs(commonDir) {
		return "", errors.New("could not resolve the Git common directory")
	}
	key := sha256.Sum256([]byte(profile.Origin + "\x00" + profile.WorkspaceID + "\x00" + commonDir))
	return filepath.Join(s.Dir, "projects", hex.EncodeToString(key[:])+".txt"), nil
}

func (s Store) Link(ctx context.Context, client *Client, checkout, projectURL string) error {
	id, err := client.projectFromURL(projectURL)
	if err != nil {
		return err
	}
	route, err := client.projectPath(id)
	if err != nil {
		return err
	}
	if err := client.request(ctx, http.MethodGet, route, "", nil, new(any)); err != nil {
		return err
	}
	path, err := s.bindingPath(ctx, client.profile, checkout)
	if err != nil {
		return err
	}
	return writePrivate(path, []byte(id+"\n"))
}

func (s Store) currentProject(ctx context.Context, client *Client, checkout string) (map[string]any, error) {
	path, err := s.bindingPath(ctx, client.profile, checkout)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("no Planee project is linked to this repository in the configured workspace; list projects and ask the user which one to use")
	}
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(string(data))
	route, err := client.projectPath(id)
	if err != nil {
		return nil, err
	}
	return projectDetail(ctx, client, route, id)
}

func projectDetail(ctx context.Context, client *Client, route, id string) (map[string]any, error) {
	result, err := client.call(ctx, http.MethodGet, route, "", nil)
	if err != nil {
		return nil, err
	}
	result["url"] = client.profile.Origin + "/w/" + client.profile.WorkspaceID + "/projects/" + id
	return result, nil
}
