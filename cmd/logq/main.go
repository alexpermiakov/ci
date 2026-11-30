package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"strings"
)

type LogEntry struct {
	Time   string `json:"time"`
	Level  string `json:"level"`
	Msg    string `json:"msg"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Status int    `json:"status"`
	Dur_ms int    `json:"dur_ms"`
}

type LevelProbe struct {
	Level string `json:"level"`
}

func main() {
	level := flag.String("level", "", "filter logs by provided level")
	flag.Parse()

	if flag.NArg() < 1 {
		log.Fatal("usage: prog [-level LEVEL] file.jsonl")
	}

	file, err := os.Open(flag.Arg(0))

	if err != nil {
		log.Fatal("Cannot open file", err)
	}
	defer file.Close()

	ParseViaEncodeDecode(file, *level)
	//ParseViaRawMessage(file, *level)
	//ParseViaReadBytes(file, *level)
}

func ParseViaEncodeDecode(r io.Reader, level string) {
	dest := bufio.NewWriter(os.Stdout)
	defer dest.Flush()

	dec := json.NewDecoder(r)
	enc := json.NewEncoder(dest)

	for {
		rec := LogEntry{}
		err := dec.Decode(&rec)

		if err == io.EOF {
			dest.Flush()
			break
		}

		if err != nil {
			log.Fatal(err)
		}

		if strings.EqualFold(level, rec.Level) {
			enc.Encode(rec)
		}
	}
}

func ParseViaRawMessage(r io.Reader, level string) {
	dest := bufio.NewWriter(os.Stdout)
	defer dest.Flush()

	dec := json.NewDecoder(r)

	for {
		raw := json.RawMessage{}
		err := dec.Decode(&raw)
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatal(err)
		}

		probe := LevelProbe{}
		if err := json.Unmarshal(raw, &probe); err != nil {
			log.Fatal(err)
		}

		if strings.EqualFold(level, probe.Level) {
			dest.Write(raw)
			dest.WriteByte('\n')
		}
	}
}

func ParseViaReadBytes(r io.Reader, level string) {
	dest := bufio.NewWriter(os.Stdout)
	defer dest.Flush()
	br := bufio.NewReader(r)

	for {
		line, err := br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			log.Fatal(err)
		}
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			if err == io.EOF {
				break
			}
			continue
		}

		probe := LevelProbe{}
		if err := json.Unmarshal(line, &probe); err != nil {
			log.Fatal(err)
		}
		if strings.EqualFold(level, probe.Level) {
			dest.Write(line)
			dest.WriteByte('\n')
		}
		if err == io.EOF {
			break
		}
	}
}
