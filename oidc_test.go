package vaultkv_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/cloudfoundry-community/vaultkv"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// This is a spec rather than a plain test because the login listens on a fixed
// port, and a parallel run repeats plain tests in every process.
var _ = Describe("OIDC login", func() {
	It("should return the token and set it on the client", func() {
		if runtime.GOOS == "windows" {
			Skip("the browser stand-in is a shell script")
		}

		By("putting a stand-in for the browser opener on the PATH")
		bin := GinkgoT().TempDir()
		for _, name := range []string{"open", "xdg-open"} {
			Expect(os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0755)).To(Succeed())
		}
		GinkgoT().Setenv("PATH", bin)

		mux := http.NewServeMux()
		mux.HandleFunc("/v1/auth/oidc/oidc/auth_url", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data": {"auth_url": "http://127.0.0.1/login"}}`))
		})
		mux.HandleFunc("/v1/auth/oidc/oidc/callback", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"auth": {"client_token": "new-token"}}`))
		})
		srv := httptest.NewServer(mux)
		defer srv.Close()

		srvURL, err := url.Parse(srv.URL)
		Expect(err).NotTo(HaveOccurred())
		client := &vaultkv.Client{VaultURL: srvURL, AuthToken: "old-token", Client: &http.Client{}}

		type result struct {
			output *vaultkv.AuthOutput
			err    error
		}
		done := make(chan result, 1)
		go func() {
			output, err := client.AuthOIDCMount("oidc")
			done <- result{output, err}
		}()

		By("following the provider's redirect to the local callback")
		Eventually(func() error {
			resp, err := http.Get("http://localhost:8250/oidc/callback?state=s&code=c")
			if err != nil {
				return err
			}
			return resp.Body.Close()
		}, 10*time.Second, 50*time.Millisecond).Should(Succeed())

		var got result
		Eventually(done, 10*time.Second).Should(Receive(&got))
		Expect(got.err).NotTo(HaveOccurred())
		Expect(got.output.ClientToken).To(Equal("new-token"))
		Expect(client.AuthToken).To(Equal("new-token"))
	})
})
