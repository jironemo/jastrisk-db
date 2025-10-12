package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
)

func main() {
	conn, err := net.Dial("tcp", "localhost:9000")
	if err != nil {
		fmt.Println("Could not connect to server:", err)
		return
	}
	fmt.Println("Connected to Jastrisk DBMS server at localhost:9000")
	defer conn.Close()
	reader := bufio.NewReader(os.Stdin)
	serverReader := bufio.NewReader(conn)
	for {
		fmt.Print("jastrisk > ")
		input, err := reader.ReadString(';')
		if err != nil {
			fmt.Println("Error reading input:", err)
			break
		}
		input = input[:len(input)-1] // remove newline
		input = strings.TrimSpace(input)
		input = strings.TrimSuffix(input, ";")
		if len(input) == 0 {
			continue
		}
		fmt.Fprintln(conn, input)
		if input == "exit()" {
			fmt.Print("Exiting.")
			break
		}
		var meta string
		for {
			response, err := serverReader.ReadString('\n')
			if err != nil {
				fmt.Println("Server disconnected.")
				return
			}
			if response == "END\n" || response == "Exiting.\n" {
				break
			}
			if len(response) >= 5 && response[:5] == "META:" {
				meta = response
			} else {
				fmt.Print(response)
			}
		}
		if meta != "" {
			fmt.Print(meta)
		}
	}
}
