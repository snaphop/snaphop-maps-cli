package cli

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/snaphop/snaphop-maps-cli/internal/credentials"
)

// controlPlaneToken is shaped as the control plane mints its API tokens: sh_, an 8-character prefix, _ and
// a 43-character secret, each base64url.
var controlPlaneToken = "sh_Ab3_x-9Z_" + strings.Repeat("Qw7-", 10) + "Rt_"

// behindTheControlPlane is a fake of SnapHop Maps behind the control plane, at /maps, with a harness whose
// $SNAPHOP_TOKEN is for it.
func behindTheControlPlane(t *testing.T, respond func(request) answer) (*service, *harness) {
	t.Helper()
	s := newServiceAt(t, "/maps", respond)
	h := newHarness(t, s)
	h.vars["SNAPHOP_MAPS_URL"] = s.server.URL + "/maps"
	h.vars["SNAPHOP_TOKEN"] = controlPlaneToken
	return s, h
}

// gatewayError is an error as the control plane's gateway or SnapHop Maps writes one.
func gatewayError(status int, code, message string) answer {
	body, _ := json.Marshal(map[string]any{"error": map[string]string{"code": code, "message": message}, "requestId": "r1"})
	return answer{status: status, header: http.Header{"Content-Type": {"application/json"}}, body: string(body)}
}

// apiMoved is SnapHop Maps' answer on its own address once it runs behind the control plane.
func apiMoved() answer {
	return gatewayError(http.StatusGone, "API_MOVED", "SnapHop Maps' API moved to https://api.snaphop.ai/v1/workspaces/{workspace}/maps/ "+
		"and its MCP server to https://mcp.snaphop.ai/maps. Maps API keys no longer work. Create an API token at https://dash.snaphop.ai.")
}

func TestATokenGoesToTheControlPlaneAsABearerHeader(t *testing.T) {
	t.Parallel()
	s, h := behindTheControlPlane(t, func(request) answer { return tool(map[string]any{"maps": []any{}}) })
	h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
	h.keep(credentials.Account{APIKey: "shk_kept_key"})
	h.run("list-maps").success(t)
	r := s.only()
	if r.Auth != "Bearer "+controlPlaneToken || r.Arguments["apiKey"] != nil {
		t.Fatalf("Authorization %q, arguments %v", r.Auth, r.Arguments)
	}
	// The flag still comes first.
	h.run("list-maps", "--api-key", "shk_flag_key").success(t)
	if r := s.received()[1]; r.Auth != "Bearer shk_flag_key" {
		t.Fatalf("Authorization %q", r.Auth)
	}
}

func TestTheTokenDecidesTheDefaultService(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, token, key, source string
		url, endpoint            string
		controlPlane             bool
	}{
		{name: "token", token: controlPlaneToken, source: "token", url: ControlPlaneURL, endpoint: ControlPlaneURL, controlPlane: true},
		{name: "token and key", token: controlPlaneToken, key: "shk_legacy_key", source: "token", url: ControlPlaneURL, endpoint: ControlPlaneURL, controlPlane: true},
		{name: "key", key: "shk_legacy_key", source: "environment", url: DefaultURL, endpoint: DefaultURL + "/mcp"},
		{name: "neither", source: "none", url: DefaultURL, endpoint: DefaultURL + "/mcp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, nil)
			h.vars["SNAPHOP_TOKEN"], h.vars["SNAPHOP_MAPS_API_KEY"] = tc.token, tc.key
			out := h.run("credentials").success(t)
			if out["url"] != tc.url || out["endpoint"] != tc.endpoint || out["keySource"] != tc.source || out["controlPlane"] != tc.controlPlane {
				t.Fatalf("credentials = %v", out)
			}
		})
	}
}

func TestTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"https://maps.snaphop.ai":      "https://maps.snaphop.ai/mcp",
		"https://maps.snaphop.ai/":     "https://maps.snaphop.ai/mcp",
		"https://maps.snaphop.ai/mcp":  "https://maps.snaphop.ai/mcp",
		"https://mcp.snaphop.ai/maps":  "https://mcp.snaphop.ai/maps",
		"https://MCP.snaphop.ai/maps/": "https://mcp.snaphop.ai/maps",
		"http://localhost:8084":        "http://localhost:8084/mcp",
	}
	for raw, want := range cases {
		service, err := serviceURL(raw, "--url")
		if got := (&invocation{service: service}).endpoint(); err != nil || got != want {
			t.Errorf("endpoint of %q = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestATokenOnlyGoesToItsService(t *testing.T) {
	t.Parallel()
	s := newService(t, never(t))
	h := newHarness(t, s)
	h.vars["SNAPHOP_TOKEN"] = controlPlaneToken
	// The environment names the fake as the token's service; --url alone sends it nowhere else.
	p := h.run("list-maps", "--url", "http://localhost:1").failure(t, exitUsage, "API_KEY_REQUIRED")
	if !strings.Contains(p.Hint, "$SNAPHOP_TOKEN is only sent to $SNAPHOP_MAPS_URL") {
		t.Fatalf("hint %q", p.Hint)
	}
	// Without $SNAPHOP_MAPS_URL, the token is for the control plane alone.
	delete(h.vars, "SNAPHOP_MAPS_URL")
	h.run("list-maps", "--url", s.server.URL).failure(t, exitUsage, "API_KEY_REQUIRED")
	// Nor to SnapHop Maps' own address, which takes no token, even when the environment names it.
	h = newHarness(t, nil)
	h.vars["SNAPHOP_TOKEN"], h.vars["SNAPHOP_MAPS_URL"] = controlPlaneToken, "https://Maps.SnapHop.ai/"
	if out := h.run("credentials").success(t); out["keySource"] != "none" || out["controlPlane"] != false || out["url"] != DefaultURL {
		t.Fatalf("credentials = %v", out)
	}
	h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
	if out := h.run("credentials").success(t); out["keySource"] != "environment" {
		t.Fatalf("credentials = %v", out)
	}
	// And a SnapHop Maps API key is not for the control plane.
	h = newHarness(t, nil)
	h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
	p = h.run("list-maps", "--url", ControlPlaneURL).failure(t, exitUsage, "API_KEY_REQUIRED")
	if p.Hint != tokenHint {
		t.Fatalf("hint %q", p.Hint)
	}
}

func TestToolsThatMovedAreRefusedBehindTheControlPlane(t *testing.T) {
	t.Parallel()
	lines := map[string][]string{
		"register_agent":    {"register-agent", "--name", "A"},
		"get_account":       {"get-account"},
		"invite_person":     {"invite-person", "--email", "ana@example.com", "--role", "EDITOR"},
		"list_invitations":  {"list-invitations"},
		"revoke_invitation": {"revoke-invitation", "i1"},
		"list_members":      {"list-members"},
		"remove_member":     {"remove-member", "u1", "--yes"},
		"replace_key":       {"replace-key"},
	}
	if len(lines) != len(movedTools) {
		t.Fatalf("%d command lines for %d moved tools", len(lines), len(movedTools))
	}
	for tool, line := range lines {
		t.Run(tool, func(t *testing.T) {
			t.Parallel()
			s, h := behindTheControlPlane(t, never(t))
			for _, args := range [][]string{line, {"call", tool, "--args", "{}"}} {
				p := h.run(args...).failure(t, exitUsage, "MOVED_TO_DASHBOARD")
				if !strings.Contains(p.Message, DashboardURL) || p.Hint != movedTools[tool] || !strings.Contains(p.Hint, DashboardURL) {
					t.Fatalf("%v: %+v", args, p)
				}
			}
			if _, kept := h.kept(); kept || len(s.received()) != 0 {
				t.Fatalf("kept %v after %d requests", kept, len(s.received()))
			}
		})
	}
	// The control plane's address alone is enough to know, with no token at all.
	h := newHarness(t, nil)
	h.run("register-agent", "--name", "A", "--url", ControlPlaneURL).failure(t, exitUsage, "MOVED_TO_DASHBOARD")
}

func TestAServerWithoutAMovedToolSaysWhereItWent(t *testing.T) {
	t.Parallel()
	s := newService(t, func(request) answer {
		return refusal(map[string]any{"error": map[string]any{"code": "UNKNOWN_TOOL", "message": "There is no tool named that"}})
	})
	h := newHarness(t, s)
	h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
	p := h.run("list-members").failure(t, exitRefused, "UNKNOWN_TOOL")
	if !strings.Contains(p.Hint, DashboardURL) || !strings.HasSuffix(p.Hint, movedTools["list_members"]) {
		t.Fatalf("hint %q", p.Hint)
	}
	// A tool that never moved keeps the usual next step.
	if p := h.run("get-map", "m1").failure(t, exitRefused, "UNKNOWN_TOOL"); p.Hint != refusalHints["UNKNOWN_TOOL"] {
		t.Fatalf("hint %q", p.Hint)
	}
}

func TestAPIMovedSaysWhereToGo(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"list-maps"}, {"ping"}, {"register-agent", "--name", "A", "--no-save"}} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			s := newService(t, func(request) answer { return apiMoved() })
			h := newHarness(t, s)
			h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
			o := h.run(args...)
			p := o.failure(t, exitRefused, "API_MOVED")
			if p.Status != http.StatusGone || !strings.Contains(p.Message, ControlPlaneURL) {
				t.Fatalf("error %+v", p)
			}
			for _, want := range []string{ControlPlaneURL, DashboardURL, "$SNAPHOP_TOKEN", "Do not register again"} {
				if !strings.Contains(p.Hint, want) {
					t.Errorf("hint %q lacks %q", p.Hint, want)
				}
			}
			var detail map[string]string
			if json.Unmarshal(p.Detail, &detail) != nil || detail["mcpUrl"] != ControlPlaneURL || detail["tokens"] != DashboardURL {
				t.Fatalf("detail %s", p.Detail)
			}
			// Nothing is sent anywhere else, and the key is not printed.
			if len(s.received()) != 1 || strings.Contains(o.stderr, "shk_legacy_key") {
				t.Fatalf("%d requests; stderr %s", len(s.received()), o.stderr)
			}
		})
	}
	// A 410 that is not the service's own is no move.
	s := newService(t, func(request) answer { return answer{status: http.StatusGone, body: "gone"} })
	h := newHarness(t, s)
	h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
	h.run("list-maps").failure(t, exitTransport, "HTTP_410")
}

func TestTheControlPlanesRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		answer answer
		code   string
		hint   string
	}{
		{gatewayError(http.StatusUnauthorized, "TOKEN_INVALID", "API token is invalid, expired, or revoked"), "API_KEY_INVALID", "create a new API token"},
		{gatewayError(http.StatusForbidden, "SCOPE_DENIED", "Token has no scopes for this product"), "SCOPE_DENIED", "may not have SnapHop Maps"},
		{gatewayError(http.StatusForbidden, "WORKSPACE_FORBIDDEN", "Token is not authorized for this workspace"), "WORKSPACE_FORBIDDEN", "maps:workspace:read"},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			t.Parallel()
			_, h := behindTheControlPlane(t, func(request) answer { return tc.answer })
			o := h.run("list-maps")
			p := o.failure(t, exitRefused, tc.code)
			if !strings.Contains(p.Hint, tc.hint) || !strings.Contains(p.Hint, DashboardURL) || strings.Contains(o.stderr, controlPlaneToken) {
				t.Fatalf("error %+v; stderr %s", p, o.stderr)
			}
		})
	}
	// Such a code from something else, without the service's own body, is not the control plane's refusal.
	_, h := behindTheControlPlane(t, func(request) answer { return answer{status: http.StatusForbidden, body: "forbidden"} })
	h.run("list-maps").failure(t, exitTransport, "HTTP_403")
}

func TestRPCCommandsSendTheTokenOnlyToTheControlPlane(t *testing.T) {
	t.Parallel()
	s, h := behindTheControlPlane(t, func(r request) answer {
		if r.Method == "tools/list" {
			return result(map[string]any{"tools": []any{}})
		}
		return result(map[string]any{})
	})
	for _, command := range []string{"tools", "guide", "ping"} {
		h.run(command).success(t)
	}
	for _, r := range s.received() {
		if r.Auth != "Bearer "+controlPlaneToken {
			t.Fatalf("%s sent Authorization %q", r.Method, r.Auth)
		}
	}
	// To a SnapHop Maps plane they send nothing, as before.
	legacy := newService(t, func(request) answer { return result(map[string]any{}) })
	h = newHarness(t, legacy)
	h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
	h.run("ping").success(t)
	if r := legacy.only(); r.Auth != "" {
		t.Fatalf("ping sent Authorization %q", r.Auth)
	}
}

func TestNoErrorEchoesAToken(t *testing.T) {
	t.Parallel()
	// The run's own token, and one it never knew of, are both taken out of what a body echoes.
	unknown := "sh_Zz9-Yy8x_" + strings.Repeat("aB3-", 10) + "xYz"
	_, h := behindTheControlPlane(t, func(request) answer {
		return answer{status: http.StatusBadRequest, body: "bad token " + controlPlaneToken + " or " + unknown}
	})
	o := h.run("list-maps")
	o.failure(t, exitTransport, "HTTP_400")
	if strings.Contains(o.stderr, controlPlaneToken) || strings.Contains(o.stderr, unknown) || !strings.Contains(o.stderr, "[REDACTED] or [REDACTED]") {
		t.Fatalf("stderr %s", o.stderr)
	}
	if !keyShape.MatchString(unknown) {
		t.Fatal("a control plane token is not shaped as a key")
	}
}

// TestTheMovedToolsLeaveThePlatformsTools holds movedTools to snaphop-maps ADR 0068: behind the control
// plane, SnapHop Maps offers exactly the tools of McpTools.PLATFORM, and the rest moved.
func TestTheMovedToolsLeaveThePlatformsTools(t *testing.T) {
	t.Parallel()
	platform := []string{"create_map", "get_installation", "get_map", "list_activity", "list_maps", "list_releases",
		"publish_map", "rollback_map", "update_map", "withdraw_map"}
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	data, _ := testdata.ReadFile("testdata/tools.json")
	if err := json.Unmarshal(data, &listed); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, tool := range listed.Tools {
		if _, moved := movedTools[tool.Name]; !moved {
			left = append(left, tool.Name)
		}
	}
	slices.Sort(left)
	if !slices.Equal(left, platform) || len(left)+len(movedTools) != len(listed.Tools) {
		t.Fatalf("tools left behind the control plane %v, want %v", left, platform)
	}
	for _, cmd := range commands() {
		_, moved := movedTools[cmd.Tool]
		if cmd.LegacyOnly != moved || (moved && !strings.Contains(cmd.Description, "MOVED_TO_DASHBOARD")) {
			t.Errorf("%s: legacyOnly %v", cmd.Name, cmd.LegacyOnly)
		}
	}
}

func TestATokenNeverGoesToSnapHopMapsOwnHost(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"https://maps.snaphop.ai/mcp", "https://maps.snaphop.ai.", "https://maps.snaphop.ai:443",
		"HTTPS://MAPS.SNAPHOP.AI", "https://Maps.SnapHop.AI./mcp/"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, nil)
			h.vars["SNAPHOP_TOKEN"], h.vars["SNAPHOP_MAPS_URL"] = controlPlaneToken, address
			if out := h.run("credentials").success(t); out["keySource"] != "none" || out["controlPlane"] != false {
				t.Fatalf("credentials = %v", out)
			}
			// The SnapHop Maps API key goes there instead.
			h.vars["SNAPHOP_MAPS_API_KEY"] = "shk_legacy_key"
			if out := h.run("credentials").success(t); out["keySource"] != "environment" {
				t.Fatalf("credentials = %v", out)
			}
		})
	}
	for address, legacy := range map[string]bool{"https://maps.snaphop.ai": true, ControlPlaneURL: false,
		"https://maps.snaphop.ai.example.com": false, "http://localhost:8084": false, "%": false} {
		if legacyHost(address) != legacy {
			t.Errorf("legacyHost(%q) = %v", address, !legacy)
		}
	}
}

func TestOnlyTheControlPlanesTokenRefusalsAreAboutTheToken(t *testing.T) {
	t.Parallel()
	correlated := func(a answer) answer {
		if a.header == nil {
			a.header = http.Header{}
		}
		a.header.Set("X-SnapHop-Correlation-Id", "req_7f3a")
		return a
	}
	cases := []struct {
		name   string
		answer answer
		exit   int
		code   string
		hint   string
		known  bool
	}{
		{"token required", gatewayError(http.StatusUnauthorized, "TOKEN_REQUIRED", "An API token is required"), exitRefused, "TOKEN_REQUIRED", tokenHint, false},
		{"assertion expired", answer{status: http.StatusUnauthorized, body: `{"error":"ASSERTION_EXPIRED"}`}, exitTransport, "ASSERTION_EXPIRED", "Try again", true},
		{"assertion replayed", answer{status: http.StatusUnauthorized, body: `{"error":"ASSERTION_REPLAYED"}`}, exitTransport, "ASSERTION_REPLAYED", "Try again", true},
		{"another code", gatewayError(http.StatusUnauthorized, "SESSION_ENDED", "Ended"), exitTransport, "SESSION_ENDED", "Try again", true},
		{"a sentence", answer{status: http.StatusUnauthorized, body: `{"error":"Not allowed here"}`}, exitTransport, "HTTP_401", "Try again", true},
		{"signing unavailable", gatewayError(http.StatusServiceUnavailable, "SIGNING_UNAVAILABLE", "The gateway cannot sign requests"), exitTransport, "SIGNING_UNAVAILABLE", "did not pass the request on", true},
		{"upstream busy", gatewayError(http.StatusServiceUnavailable, "UPSTREAM_BUSY", "The product is busy. Try again shortly."), exitTransport, "UPSTREAM_BUSY", "did not pass the request on", true},
		{"product not found", gatewayError(http.StatusNotFound, "PRODUCT_NOT_FOUND", "Unknown product"), exitTransport, "PRODUCT_NOT_FOUND", ControlPlaneURL, true},
		{"route not found", gatewayError(http.StatusNotFound, "NOT_FOUND", "Unknown gateway route"), exitTransport, "NOT_FOUND", ControlPlaneURL, true},
		{"another refusal", answer{status: http.StatusBadRequest, body: "bad"}, exitTransport, "HTTP_400", ControlPlaneURL, true},
		{"unreadable", answer{status: http.StatusOK, body: "<html>"}, exitTransport, "INVALID_RESPONSE", ControlPlaneURL, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, h := behindTheControlPlane(t, func(request) answer { return correlated(tc.answer) })
			p := h.run("list-maps").failure(t, tc.exit, tc.code)
			if !strings.Contains(p.Hint, tc.hint) || p.CorrelationID != "req_7f3a" || strings.Contains(p.Hint, DefaultURL) {
				t.Fatalf("error %+v", p)
			}
			if tc.exit == exitTransport && (p.OutcomeKnown == nil || *p.OutcomeKnown != tc.known) {
				t.Fatalf("outcomeKnown %v", p.OutcomeKnown)
			}
		})
	}
	// A 503 the control plane did not name may have been carried out.
	_, h := behindTheControlPlane(t, func(request) answer { return answer{status: http.StatusServiceUnavailable} })
	if p := h.run("list-maps").failure(t, exitTransport, "HTTP_503"); *p.OutcomeKnown {
		t.Fatalf("error %+v", p)
	}
}

func TestARefusalCarriesItsCorrelationID(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		`{"error": {"code": "MAP_NOT_FOUND", "message": "No such map"}}`:                            "req_1",
		`{"error": {"code": "MAP_NOT_FOUND", "message": "No such map", "correlationId": "theirs"}}`: "theirs",
	}
	for body, want := range cases {
		_, h := behindTheControlPlane(t, func(request) answer {
			var structured any
			_ = json.Unmarshal([]byte(body), &structured)
			a := refusal(structured)
			a.header = http.Header{"X-Snaphop-Correlation-Id": {"req_1"}}
			return a
		})
		if p := h.run("get-map", "m1").failure(t, exitRefused, "MAP_NOT_FOUND"); p.CorrelationID != want {
			t.Fatalf("correlationId %q, want %q", p.CorrelationID, want)
		}
	}
	_, h := behindTheControlPlane(t, func(request) answer {
		a := refusal("no")
		a.header = http.Header{"X-Snaphop-Correlation-Id": {"req_2"}}
		return a
	})
	if p := h.run("get-map", "m1").failure(t, exitRefused, "REFUSED"); p.CorrelationID != "req_2" {
		t.Fatalf("error %+v", p)
	}
}

func TestAPartOfATokenIsRedacted(t *testing.T) {
	t.Parallel()
	for _, part := range []string{"sh_Ab3_x-9Z_Qw7-Qw7-", "sh_Ab3_x-9Z_Qw7-Qw7-Qw7-Qw7-Qw7"} {
		if got := keyShape.ReplaceAllString("token "+part+" end", "[REDACTED]"); got != "token [REDACTED] end" {
			t.Errorf("%q redacted as %q", part, got)
		}
	}
}
