package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"provisions-loyalty/lib/db"
	"provisions-loyalty/lib/devicekey"
	"provisions-loyalty/loyalty/model"
)

func main() {
	name := flag.String("name", "", "till name, for example till-01")
	off := flag.Bool("off", false, "switch the named till off instead of creating it")
	on := flag.Bool("on", false, "switch the named till back on")
	flag.Parse()
	if *name == "" {
		log.Fatal("give the till name with -name")
	}

	ctx := context.Background()
	pool := db.ConnectToDB()
	defer pool.Close()

	device := model.Device{Name: *name}
	if *off || *on {
		found, err := device.SetDeviceActive(ctx, pool, *on)
		if err != nil {
			log.Fatal(err)
		}
		if !found {
			log.Fatalf("no till named %s", *name)
		}
		fmt.Printf("%s is now %s\n", *name, map[bool]string{true: "on", false: "off"}[*on])
		return
	}

	key, err := devicekey.New()
	if err != nil {
		log.Fatal(err)
	}
	if err := device.CreateDevice(ctx, pool, devicekey.Hash(key)); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("created %s (%s)\nkey: %s\nThis key is shown once. Enter it on the till when pairing.\n", device.Name, device.ID, key)
}
