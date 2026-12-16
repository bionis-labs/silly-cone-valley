package e2e_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json/v2"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/webfetch"
)

type githubNames struct {
	mu    sync.Mutex
	asked []string
}

func (n *githubNames) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked = append(n.asked, host)
	return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
}

func githubCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "codeload.github.com"}, DNSNames: []string{"codeload.github.com"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	parsed, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}

func githubArchive(t *testing.T, commit string, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zipped := gzip.NewWriter(&buf)
	w := tar.NewWriter(zipped)
	require.NoError(t, w.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": commit}}))
	for name, data := range files {
		require.NoError(t, w.WriteHeader(&tar.Header{Name: "repo-" + commit + "/" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(data))}))
		_, err := w.Write([]byte(data))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, zipped.Close())
	return buf.Bytes()
}

type installWalkSnapshot struct {
	Skills []struct {
		ID     string `json:"id"`
		Source string `json:"source"`
		Hash   string `json:"hash"`
		Origin struct {
			Kind   string `json:"kind"`
			Source string `json:"source"`
			Path   string `json:"path"`
			Commit string `json:"commit"`
		} `json:"origin"`
	} `json:"skills"`
	Personas []struct {
		ID      string   `json:"id"`
		Enabled []string `json:"enabled"`
	} `json:"personas"`
	Catalogue []struct {
		Name      string `json:"name"`
		Installed bool   `json:"installed"`
	} `json:"catalogue"`
}

func TestSkillsInstallWalk_ACatalogueSkillIsFetchedAtItsPinnedCommitReviewedInstalledAndSwitchedOnForAPersona(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	catalogue, err := skillfs.Catalogue()
	require.NoError(t, err)
	i := slices.IndexFunc(catalogue, func(c domain.CatalogueSkill) bool { return c.Ref.Name() == "grilling" })
	require.GreaterOrEqual(t, i, 0)
	ref := catalogue[i].Ref
	var mu sync.Mutex
	var served []string
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		served = append(served, r.Host+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-gzip")
		w.Write(githubArchive(t, ref.Commit(), map[string]string{
			ref.Path() + "/SKILL.md":        "---\nname: grilling\ndescription: Use when asked to grill a plan.\n---\nASK-ONE-QUESTION-MARKER\n",
			ref.Path() + "/references/a.md": "a reference",
			"other/SKILL.md":                "---\nname: other\ndescription: d\n---\nx",
		}))
	}))
	cert, roots := githubCertificate(t)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	t.Cleanup(server.Close)
	names := &githubNames{}
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, server.Listener.Addr().String())
	}
	w := newTaskWorldOpts(t, false, nil, []bridges.Option{bridges.WithWebNetwork(webfetch.Network{Resolver: names, Dial: dial, Roots: roots})})
	a := serveAPI(t, w)

	var review struct {
		Result struct {
			Commit string `json:"commit"`
			Skill  struct {
				Hash     string `json:"hash"`
				Contents []struct {
					Path string `json:"path"`
					Text string `json:"text"`
				} `json:"contents"`
			} `json:"skill"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("skill.preview", `{"catalogue":"grilling"}`), &review))
	require.Equal(t, ref.Commit(), review.Result.Commit)
	require.Len(t, review.Result.Skill.Contents, 2)
	require.Contains(t, review.Result.Skill.Contents[0].Text+review.Result.Skill.Contents[1].Text, "ASK-ONE-QUESTION-MARKER")
	a.refused("skill.install", `{"catalogue":"grilling","hash":"0000"}`, http.StatusConflict, "conflict")
	a.ok("skill.install", `{"catalogue":"grilling","hash":"`+review.Result.Skill.Hash+`"}`)
	a.ok("persona.set_skill", `{"persona_id":"dinesh","skill_id":"grilling","enabled":true}`)

	var snap installWalkSnapshot
	a.get("/api/v1/snapshot/skills", &snap)
	var found bool
	for _, s := range snap.Skills {
		if s.ID == "grilling" {
			found = true
			require.Equal(t, "installed", s.Source)
			require.Equal(t, "catalogue", s.Origin.Kind)
			require.Equal(t, ref.Source(), s.Origin.Source)
			require.Equal(t, ref.Path(), s.Origin.Path)
			require.Equal(t, ref.Commit(), s.Origin.Commit)
			require.Equal(t, review.Result.Skill.Hash, s.Hash)
		}
	}
	require.True(t, found)
	for _, p := range snap.Personas {
		if p.ID == "dinesh" {
			require.Contains(t, p.Enabled, "grilling")
		}
	}
	require.FileExists(t, filepath.Join(w.cfg.SkillsDir(), "installed", "grilling", "references", "a.md"))
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{"codeload.github.com/" + ref.Source() + "/tar.gz/" + ref.Commit()}, slices.Compact(served))
	require.NoFileExists(t, filepath.Join(w.cfg.Home, ".claude", "skills", "grilling"), "nothing is written in the owner's folder")
	_, err = os.Stat(filepath.Join(w.cfg.Home, ".claude"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
