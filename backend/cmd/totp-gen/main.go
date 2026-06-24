// Package main provides a simple command-line utility to generate a TOTP (Time-based One-time Password) code
// using a provided base32 secret. This is helpful for local development and verifying MFA setup.
package main

import (
	"ecommerce/internal/util"
	"fmt"
	"os"
	"time"
)

// main is the entry point for the totp-gen CLI utility.
// It expects a single command-line argument: the base32 secret.
// It calculates the current 30-second time-step index, uses the internal utility function
// to generate the 6-digit TOTP code, and prints the result to standard output.
func main() {
	// Ensure that the secret argument is provided.
	if len(os.Args) < 2 {
		fmt.Println("Usage: totp-gen <secret>")
		os.Exit(1)
	}
	secret := os.Args[1]

	// Calculate the current 30-second epoch time step.
	step := time.Now().Unix() / 30

	// Generate the TOTP code using the shared utility function.
	code, err := util.GenerateTOTPCode(secret, step)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	// Output the generated code.
	fmt.Println(code)
}
