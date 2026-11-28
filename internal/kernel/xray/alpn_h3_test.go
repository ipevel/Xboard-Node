package xray

import (
	"encoding/json"
	"testing"

	"github.com/cedar2025/xboard-node/internal/kernel"
	"github.com/cedar2025/xboard-node/internal/model"
	"github.com/cedar2025/xboard-node/internal/panel"
)

// tlsAlpn extracts streamSettings.tlsSettings.alpn from a built config's
// first inbound. Returns (value, present).
func tlsAlpnH3(t *testing.T, nc panel.NodeConfig) (any, bool) {
	t.Helper()
	cfg := buildConfig(testKernelCfg, testNodeSpec(&nc), testUsers, kernel.TLSCert{})
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	inbounds := parsed["inbounds"].([]interface{})
	ib := inbounds[0].(map[string]interface{})
	ss := ib["streamSettings"].(map[string]interface{})
	tsRaw, ok := ss["tlsSettings"]
	if !ok {
		return nil, false
	}
	ts := tsRaw.(map[string]interface{})
	alpn, ok := ts["alpn"]
	return alpn, ok
}

// TestBuildConfig_NetworkSettingsALPN proves the panel's free-form JSON box
// (network_settings.alpn) drives h3 — the user-editable knob — and takes
// priority over tls_settings.alpn.
func TestBuildConfig_NetworkSettingsALPN(t *testing.T) {
	nc := panel.NodeConfig{
		Protocol:   "vless",
		ServerPort: 56119,
		Network:    "xhttp",
		TLS:        1,
		TLSSettings: map[string]interface{}{
			"server_name": "pxc-hk-cm.88088008.xyz",
		},
		NetworkSettings: map[string]interface{}{
			"mode": "auto",
			"path": "/yourpath",
			"alpn": []interface{}{"h3"},
		},
	}
	alpn, present := tlsAlpnH3(t, nc)
	if !present {
		t.Fatal("network_settings.alpn not honored")
	}
	arr, ok := alpn.([]interface{})
	if !ok || len(arr) != 1 || arr[0] != "h3" {
		t.Fatalf("want [h3], got %#v", alpn)
	}
	if !bindsSharedUDPPort(testNodeSpec(&nc)) {
		t.Fatal("xhttp+network_settings.alpn=h3 should bind shared UDP port")
	}
}

// TestBuildConfig_NoALPNOmitted keeps field absent so node stays on TCP.
func TestBuildConfig_NoALPNOmitted(t *testing.T) {
	nc := panel.NodeConfig{
		Protocol:    "vless",
		ServerPort:  56119,
		Network:     "xhttp",
		TLS:         1,
		TLSSettings: map[string]interface{}{"server_name": "pxc-hk-cm.88088008.xyz"},
		NetworkSettings: map[string]interface{}{
			"mode": "auto",
			"path": "/yourpath",
		},
	}
	if alpn, present := tlsAlpnH3(t, nc); present {
		t.Fatalf("alpn should be absent, got %#v", alpn)
	}
}

// TestBindsSharedUDPPort_H3 covers the alpn matrix.
func TestBindsSharedUDPPort_H3(t *testing.T) {
	cases := []struct {
		name string
		nc   *model.NodeSpec
		want bool
	}{
		{"nil", nil, false},
		{"tuic", &model.NodeSpec{Protocol: "tuic"}, true},
		{"xhttp+ns h3", &model.NodeSpec{Protocol: "vless", Network: "xhttp",
			NetworkSettings: map[string]any{"alpn": []interface{}{"h3"}}}, true},
		{"xhttp+ts h3", &model.NodeSpec{Protocol: "vless", Network: "xhttp",
			TLSSettings: map[string]any{"alpn": []interface{}{"h3"}}}, true},
		{"xhttp+no alpn", &model.NodeSpec{Protocol: "vless", Network: "xhttp"}, false},
		{"xhttp+h2", &model.NodeSpec{Protocol: "vless", Network: "xhttp",
			NetworkSettings: map[string]any{"alpn": []interface{}{"h2"}}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := bindsSharedUDPPort(c.nc); got != c.want {
				t.Fatalf("bindsSharedUDPPort=%v want %v", got, c.want)
			}
		})
	}
}
