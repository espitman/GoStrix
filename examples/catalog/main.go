package main

import (
	"github.com/espitman/GoStrix"
	"log"
)

func main() {
	a, e := gostrix.New(AppModule())
	if e != nil {
		log.Fatal(e)
	}
	a.Run()
}
