package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
)

func main() {
	var key, admin [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		log.Fatal(err)
	}
	if _, err := rand.Read(admin[:]); err != nil {
		log.Fatal(err)
	}

	f, err := os.OpenFile(".env", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		fmt.Println("Local .env already exists. Keep its values or add JWT_SECRET and ADMIN_REGISTRATION_KEY manually.")
		return
	}
	if err != nil {
		log.Fatal(err)
	}
	_, err = fmt.Fprintf(f, "JWT_SECRET=%s\nADMIN_REGISTRATION_KEY=%s\n",
		hex.EncodeToString(key[:]), hex.EncodeToString(admin[:]))
	closeErr := f.Close()
	if err != nil {
		log.Fatal(err)
	}
	if closeErr != nil {
		log.Fatal(closeErr)
	}
	fmt.Println("Local authentication settings are available in .env.")
}
