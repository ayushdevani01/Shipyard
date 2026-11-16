// Command shipyard-microvm-probe dials a Shipyard daemon through the same code
// path the API uses (orch.DialDaemon) and reports whether it is healthy. Use it
// to check a real Lambda MicroVM: pass the endpoint and a token from
// `aws lambda-microvms create-microvm-auth-token`.
//
//	shipyard-microvm-probe -endpoint <id>.lambda-microvm.us-east-1.on.aws -token <JWE>
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/ayushdevani01/shipyard/src/service/orch"
)

func main() {
	endpoint := flag.String("endpoint", "", "MicroVM endpoint host (or host:port for a local daemon)")
	token := flag.String("token", os.Getenv("MICROVM_TOKEN"), "X-aws-proxy-auth token (or set MICROVM_TOKEN)")
	timeout := flag.Duration("timeout", 30*time.Second, "overall timeout")
	flag.Parse()
	if *endpoint == "" {
		fmt.Fprintln(os.Stderr, "usage: shipyard-microvm-probe -endpoint HOST [-token JWE]")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	start := time.Now()
	conn, err := orch.DialDaemon(ctx, *endpoint, *token)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL after %s: %v\n", time.Since(start).Round(time.Millisecond), err)
		os.Exit(1)
	}
	defer conn.Close()
	fmt.Printf("OK: daemon healthy via %s in %s\n", *endpoint, time.Since(start).Round(time.Millisecond))
}
