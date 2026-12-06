package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const AURInfo = "https://aur.archlinux.org/rpc/v5/info"

// FetchMaintainers asks the AUR who maintains each package now; a package the AUR does not know
// is left out. A variable so tests never reach the network.
var FetchMaintainers = func(ctx context.Context, names []string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	q := url.Values{"arg[]": names}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, AURInfo+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", AURInfo, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return ParseMaintainers(data)
}

func ParseMaintainers(data []byte) (map[string]string, error) {
	var r struct {
		Type    string `json:"type"`
		Error   string `json:"error"`
		Results []struct {
			Name       string  `json:"Name"`
			Maintainer *string `json:"Maintainer"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("aur info: %w", err)
	}
	if r.Type == "error" {
		return nil, fmt.Errorf("aur info: %s", r.Error)
	}
	out := map[string]string{}
	for _, p := range r.Results {
		out[p.Name] = ""
		if p.Maintainer != nil {
			out[p.Name] = *p.Maintainer
		}
	}
	return out, nil
}

// Handover is a trusted package whose maintainer is no longer the one it was reviewed under.
type Handover struct {
	Pkg      Pkg
	Reviewed string
	Now      string // empty: orphaned, or gone from the AUR
}

// SameMaintainer keeps the packages still maintained by whoever they were reviewed under.
func SameMaintainer(pkgs []Pkg, reviewed func(name string) string, current map[string]string) (ok []Pkg, changed []Handover) {
	for _, p := range pkgs {
		want, now := reviewed(p.Name), current[p.Name]
		if now != "" && now == want {
			ok = append(ok, p)
		} else {
			changed = append(changed, Handover{Pkg: p, Reviewed: want, Now: now})
		}
	}
	return ok, changed
}
