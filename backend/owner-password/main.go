package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"

	"provisions-loyalty/lib/ownerauth"
)

// main reads the owner's password from standard input and prints the hash for OWNER_PASSWORD_HASH.
func main() {
	fmt.Fprint(os.Stderr, "Owner password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		log.Fatal("no password given")
	}
	password := strings.TrimRight(line, "\r\n")
	if len(password) < 10 {
		log.Fatal("use at least 10 characters")
	}
	hash, err := ownerauth.HashPassword(password)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(hash)
}
