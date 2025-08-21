package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
)

func main() {
	ln, err := net.ResolveUDPAddr("udp", "localhost:42069")
	if err != nil {
		log.Fatal("error", "error", err)
	}

	conn, err := net.DialUDP("udp", nil, ln)
	if err != nil {
		log.Fatal("error", "error", err)
	}
	defer conn.Close()

	log.Printf("Ready to send UDP packets to %s. Type a message and press Enter.", ln)

	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Println(">")

		line, err := reader.ReadString('\n')
		if err != nil {
			log.Fatal("error", "error", err)
			continue
		}

		_, err = conn.Write([]byte(line))
		if err != nil {
			log.Fatal("error", "error", err)
		}
	}
}
