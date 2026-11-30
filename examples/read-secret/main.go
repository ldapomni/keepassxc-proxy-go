package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	keepassxc "keepassxc-proxy-go"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: read-secret association.json Group/Entry")
	}
	if err := readSecret(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
	fmt.Println("KeePassXC field retrieved.")
}

func readSecret(configPath, entryPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("read association: %w", err)
	}

	var association keepassxc.Association
	if err := json.Unmarshal(data, &association); err != nil {
		return fmt.Errorf("decode association: %w", err)
	}
	if err := association.Validate(); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client, err := keepassxc.Open(ctx, "")
	if err != nil {
		return err
	}
	defer client.Close()

	// Use the returned value here if your application needs it.
	_, err = client.GetSecret(association, entryPath, "password")
	return err
}
