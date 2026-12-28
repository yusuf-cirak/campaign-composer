package gate

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Socket is where compose.yaml puts the Docker socket.
const Socket = "/var/run/docker.sock"

const (
	// Docker 25 and later speak this version. Requests without a version are deprecated.
	dockerAPI = "http://docker/v1.44"
	// Docker waits up to 10 seconds for a killed process to end.
	dockerTimeout = 20 * time.Second
	idLength      = 12 // of the short ID, which is also the host name inside the container
)

type container struct {
	ID      string            `json:"Id"`
	State   string            `json:"State"`
	Labels  map[string]string `json:"Labels"`
	service string
}

func (c container) shortID() string { return c.ID[:min(idLength, len(c.ID))] }

type containerState struct {
	Running    bool      `json:"Running"`
	StartedAt  time.Time `json:"StartedAt"`
	FinishedAt time.Time `json:"FinishedAt"`
	Health     *struct {
		Status string `json:"Status"`
	} `json:"Health"`
}

// docker sends only the requests below. Nothing a caller writes reaches a path or a query.
type docker struct {
	client  *http.Client
	project string
}

func newDocker(socket, project string) *docker {
	return &docker{project: project, client: &http.Client{
		Timeout: dockerTimeout,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}},
	}}
}

// containers returns the project's containers of the allowed services, closed ones included, in a fixed order.
func (d *docker) containers(ctx context.Context) ([]container, error) {
	filters, err := json.Marshal(map[string][]string{"label": {
		"com.docker.compose.project=" + d.project, "com.docker.compose.oneoff=False",
	}})
	if err != nil {
		return nil, fmt.Errorf("writing the container filter: %w", err)
	}
	var all []container
	path := "/containers/json?all=true&filters=" + url.QueryEscape(string(filters))
	if err := d.call(ctx, http.MethodGet, path, http.StatusOK, &all); err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	allowed := make([]container, 0, len(all))
	for _, c := range all {
		c.service = c.Labels["com.docker.compose.service"]
		if slices.Contains(services, c.service) {
			allowed = append(allowed, c)
		}
	}
	slices.SortFunc(allowed, func(a, b container) int {
		return strings.Compare(a.service+a.ID, b.service+b.ID)
	})
	return allowed, nil
}

func (d *docker) inspect(ctx context.Context, c container) (containerState, error) {
	var answer struct {
		State containerState `json:"State"`
	}
	if err := d.call(ctx, http.MethodGet, "/containers/"+c.ID+"/json", http.StatusOK, &answer); err != nil {
		return containerState{}, fmt.Errorf("inspecting a %s container: %w", c.service, err)
	}
	return answer.State, nil
}

// kill returns once Docker reports the container as closed. The answer to the kill comes a moment earlier,
// while the container still looks running and could be chosen again.
func (d *docker) kill(ctx context.Context, c container) error {
	if err := d.call(ctx, http.MethodPost, "/containers/"+c.ID+"/kill", http.StatusNoContent, nil); err != nil {
		return fmt.Errorf("killing a %s container: %w", c.service, err)
	}
	path := "/containers/" + c.ID + "/wait?condition=not-running"
	if err := d.call(ctx, http.MethodPost, path, http.StatusOK, nil); err != nil {
		return fmt.Errorf("waiting for a %s container to close: %w", c.service, err)
	}
	return nil
}

// start does nothing to a container that already runs.
func (d *docker) start(ctx context.Context, id string) error {
	if err := d.call(ctx, http.MethodPost, "/containers/"+id+"/start", http.StatusNoContent, nil); err != nil {
		return fmt.Errorf("starting a container: %w", err)
	}
	return nil
}

func (d *docker) call(ctx context.Context, method, path string, want int, into any) error {
	request, err := http.NewRequestWithContext(ctx, method, dockerAPI+path, http.NoBody)
	if err != nil {
		return err
	}
	response, err := d.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case want:
	case http.StatusNotModified:
		return nil // already in the wanted state
	case http.StatusNotFound:
		return errGone
	case http.StatusConflict:
		return errNotRunning
	default:
		return fmt.Errorf("docker answered %s", response.Status)
	}
	if into == nil {
		return nil
	}
	return json.UnmarshalRead(response.Body, into)
}
