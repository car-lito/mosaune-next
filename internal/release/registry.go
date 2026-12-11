package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// TagState is the registry's answer for one image tag. Only a clear answer
// counts: anything else (outage, refused access, unexpected reply) is an
// error, and publication must stop.
type TagState int

const (
	TagAbsent TagState = iota + 1
	TagPresent
)

func (s TagState) String() string {
	switch s {
	case TagAbsent:
		return "absent"
	case TagPresent:
		return "present"
	}
	return "indéterminé"
}

// Registry reads tags through the OCI distribution API with a bearer token
// (ghcr.io). User and Password are optional: without them an anonymous token
// is requested, which works for a public package.
type Registry struct {
	Base     string // e.g. https://ghcr.io
	User     string
	Password string
	Client   *http.Client
}

const indexTypes = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// State answers whether repository:tag exists.
func (r Registry) State(ctx context.Context, repository, tag string) (TagState, error) {
	token, err := r.token(ctx, repository)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Base+"/v2/"+repository+"/manifests/"+url.PathEscape(tag), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", indexTypes)
	resp, err := r.Client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("registre injoignable : %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	switch resp.StatusCode {
	case http.StatusOK:
		return TagPresent, nil
	case http.StatusNotFound:
		// Absent only when the registry says so explicitly.
		var reply struct {
			Errors []struct {
				Code string `json:"code"`
			} `json:"errors"`
		}
		if json.Unmarshal(body, &reply) == nil && len(reply.Errors) > 0 {
			for _, e := range reply.Errors {
				if e.Code != "MANIFEST_UNKNOWN" && e.Code != "NAME_UNKNOWN" {
					return 0, fmt.Errorf("réponse 404 inattendue du registre (%s)", e.Code)
				}
			}
			return TagAbsent, nil
		}
		return 0, errors.New("réponse 404 du registre sans code d'erreur")
	default:
		return 0, fmt.Errorf("réponse %d du registre", resp.StatusCode)
	}
}

func (r Registry) token(ctx context.Context, repository string) (string, error) {
	query := url.Values{"scope": {"repository:" + repository + ":pull"}, "service": {strings.TrimPrefix(strings.TrimPrefix(r.Base, "https://"), "http://")}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Base+"/token?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	if r.User != "" {
		req.SetBasicAuth(r.User, r.Password)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("jeton du registre : %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("jeton du registre refusé (%d)", resp.StatusCode)
	}
	var reply struct {
		Token string `json:"token"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&reply); err != nil || reply.Token == "" {
		return "", errors.New("jeton du registre illisible")
	}
	return reply.Token, nil
}
