# Task Runner

A lightweight task runner written in Go with support for dependency resolution, optional parallel execution, and global timeout control.

## Features

* Run tasks defined in a JSON file
* Automatic dependency execution
* Optional parallel mode (`--parallel`)
* Limit max parallel workers (`--jobs N`)
* Global timeout for entire run (`--timeout N`)
* Clear error reporting

## Usage

```sh
go build -o task-runner
./task-runner [flags] <task-name>
```

### Flags

| Flag          | Description                                     |
| ------------- | ----------------------------------------------- |
| `-f <file>`   | Path to tasks JSON file (default: `tasks.json`) |
| `--parallel`  | Enable parallel execution of independent tasks  |
| `--jobs N`    | Max number of parallel tasks (default: 4)       |
| `--timeout N` | Timeout in seconds for the entire run           |

## Example tasks.json

```json
{
  "tasks": [
    {
      "name": "build",
      "cmds": ["go build ./..."],
      "deps": ["fmt"]
    },
    {
      "name": "fmt",
      "cmds": ["go fmt ./..."],
      "deps": []
    }
  ]
}
```

Run:

```sh
./task-runner build
```

## Testing the Code

To test your current implementation:

### 1. Validate dependency resolution

Create tasks with dependencies and verify that order is correct.

### 2. Test parallel execution

Use:

```json
{"tasks":[{"name":"a","cmds":["sleep 1"],"deps":[]},{"name":"b","cmds":["sleep 1"],"deps":[]},{"name":"c","cmds":[],"deps":["a","b"]}]}
```

Run with:

```sh
./task-runner --parallel --jobs 4 c
```

Should take ~1s instead of ~2s.

### 3. Test timeout behavior

```sh
./task-runner --timeout 1 slow
```

Ensure it exits with expected timeout message.

### 4. Test error handling

Make a failing command and confirm execution stops.

### 5. Test unknown tasks and missing dependencies

Both should produce clear errors.

## License

MIT
