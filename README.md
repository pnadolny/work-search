# Work Search

A local log of submitted job applications. One Go program, one SQLite file.

![Work Search](screenshot.png)

## Requirements

- Go 1.26 or newer (`go version`)

## Run

From the repository root:

```
./start.sh
```

Or:

```
go run ./cmd/worksearch
```

Open http://127.0.0.1:8081. The database file is created at `data/worksearch.db` if it does not exist. `data/` is gitignored.

Flags:

```
go run ./cmd/worksearch -addr 127.0.0.1:8081 -db data/worksearch.db
```

`./start.sh` listens on `0.0.0.0:8081` and uses `data/worksearch.db`.

Stop it with Ctrl+C. The SQLite file keeps the log.

Templates and CSS are compiled into the process. A restart is required after template or CSS changes because they are compiled into the process.

## Tests

```
go test ./internal/...
```
