package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"vpn-system/internal/server"
)

func main() {
	var mode = flag.String("mode", "server", "server | client")
	var host = flag.String("host", "127.0.0.1:8080", "controller address")
	var user = flag.String("user", "admin", "user name")
	var authKey = flag.String("auth-key", "", "authentication key")
	var nodeID = flag.String("node-id", "", "node identifier")
	var name = flag.String("name", "", "node name")
	var machineType = flag.String("machine-type", "linux", "machine type")
	var allowedIPs = flag.String("allowed-ips", "10.0.0.2/32", "CIDR list")

	flag.Parse()

	switch *mode {
	case "server":
		fmt.Printf("VPN Controller: ready for %s as user %s\n", *host, *user)
		fmt.Println("Use a REST API or embed this package in your app.")
		fmt.Println("Example: vpnctl -mode=client -host=127.0.0.1:8080 -auth-key=KEY -node-id=device-1")
		os.Exit(0)
	case "client":
		if *authKey == "" || *nodeID == "" {
			fmt.Fprintln(os.Stderr, "-auth-key and -node-id are required")
			os.Exit(2)
		}
		cfg := server.NodeRegistration{
			AuthKey:     *authKey,
			NodeID:      *nodeID,
			PublicKey:   "generated-public-key",
			Name:        *name,
			MachineType: *machineType,
			AllowedIPs:  []string{*allowedIPs},
		}
		payload, _ := json.MarshalIndent(cfg, "", "  ")
		fmt.Printf("Connecting to %s as %s\n", *host, *user)
		fmt.Println(string(payload))
		os.Exit(0)
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q\n", *mode)
		os.Exit(2)
	}
}
