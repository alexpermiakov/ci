package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

// For app.log:
// -level error prints the POST /urls 500
// -level info prints the GET /urls 200 and GET /go 302 lines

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

	if *level == "" {
		fmt.Println("usage: prog [-level LEVEL] file.jsonl")
		return
	}

	file, err := os.Open(flag.Arg(0))

	if err != nil {
		log.Fatal("Cannot open file", err)
	}
	defer file.Close()

	//err = ParseViaEncodeDecode(file, *level)
	//err = ParseViaRawMessage(file, *level)
	err = ParseViaReadBytes(file, *level)
	if err != nil {
		log.Fatal(err)
	}
}

func flush(w *bufio.Writer, err *error) {
	if flushErr := w.Flush(); flushErr != nil && *err == nil {
		*err = fmt.Errorf("flush output: %w", flushErr)
	}
}

func ParseViaEncodeDecode(r io.Reader, level string) (err error) {
	dest := bufio.NewWriter(os.Stdout)
	defer flush(dest, &err)

	dec := json.NewDecoder(r)
	enc := json.NewEncoder(dest)

	for {
		rec := LogEntry{}
		err := dec.Decode(&rec)

		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		if strings.EqualFold(level, rec.Level) {
			if err := enc.Encode(rec); err != nil {
				return err
			}
		}
	}

	return nil
}

func ParseViaRawMessage(r io.Reader, level string) (err error) {
	dest := bufio.NewWriter(os.Stdout)
	defer flush(dest, &err)

	dec := json.NewDecoder(r)

	for {
		raw := json.RawMessage{}
		err := dec.Decode(&raw)

		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		probe := LevelProbe{}
		if err := json.Unmarshal(raw, &probe); err != nil {
			return err
		}

		if strings.EqualFold(level, probe.Level) {
			dest.Write(raw)
			dest.WriteByte('\n')
		}
	}

	return nil
}

func ParseViaReadBytes(r io.Reader, level string) (err error) {
	dest := bufio.NewWriter(os.Stdout)
	defer flush(dest, &err)

	br := bufio.NewReader(r)

	for {
		line, err := br.ReadSlice('\n')

		if err != nil && err != io.EOF {
			return err
		}

		if err == io.EOF && len(line) == 0 {
			return nil
		}

		line = bytes.TrimRight(line, "\r\n")

		if len(line) == 0 {
			continue
		}

		probe := LevelProbe{}

		if err := json.Unmarshal(line, &probe); err != nil {
			log.Printf("%v", err)
			continue
		}

		if strings.EqualFold(level, probe.Level) {
			dest.Write(line)
			dest.WriteByte('\n')
		}
	}
}
