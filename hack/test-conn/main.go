package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/proxy"
)

func main() {
	proxyAddr := flag.String("proxy", "", "proxy URL, e.g. socks5://127.0.0.1:1080")
	rawURL := flag.String("url", "", "URL to fetch (http:// and https:// are supported; bare host defaults to http://)")
	flag.Parse()

	if *proxyAddr == "" || *rawURL == "" {
		fmt.Fprintln(os.Stderr, "error: --proxy and --url are required")
		flag.Usage()
		os.Exit(1)
	}

	targetURL := normalizeURL(*rawURL)

	proxyURL, err := url.Parse(*proxyAddr)
	if err != nil {
		log.Fatalf("invalid --proxy value: %v", err)
	}

	dialer, err := proxy.FromURL(proxyURL, proxy.Direct)
	if err != nil {
		log.Fatalf("cannot create proxy dialer: %v", err)
	}

	transport := &http.Transport{
		DialContext: dialer.(proxy.ContextDialer).DialContext,
	}
	client := &http.Client{Transport: transport}

	log.Printf("proxy: %s", proxyURL)
	log.Printf("fetching: %s", targetURL)

	resp, err := client.Get(targetURL)
	if err != nil {
		log.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalf("reading response body: %v", err)
	}

	log.Printf("status: %s", resp.Status)
	fmt.Println(string(body))
}

func normalizeURL(raw string) string {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	return "http://" + raw
}
