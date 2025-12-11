package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type Task struct {
	Name string   `json:"name"`
	Cmds []string `json:"cmds"`
	Deps []string `json:"deps"`
}

type TasksFile struct {
	Tasks []Task `json:"tasks"`
}

type Runner struct {
	tasksMap   map[string]Task
	done       map[string]bool
	mu         sync.Mutex
	parallel   bool
	maxWorkers int
	sem        chan struct{}
	wg         sync.WaitGroup
	errOnce    sync.Once
	err        error
}

func NewRunner(tasks []Task, parallel bool, maxWorkers int) *Runner {
	m := make(map[string]Task)
	for _, t := range tasks {
		m[t.Name] = t
	}
	if maxWorkers < 1 {
		maxWorkers = 4
	}
	r := &Runner{
		tasksMap:   m,
		done:       make(map[string]bool),
		parallel:   parallel,
		maxWorkers: maxWorkers,
		sem:        make(chan struct{}, maxWorkers),
	}
	return r
}

func (r *Runner) Run(ctx context.Context, name string) error {
	_, ok := r.tasksMap[name]
	if !ok {
		return fmt.Errorf("unknown task: %s", name)
	}
	if r.parallel {
		r.wg.Add(1)
		go r.runRecursive(ctx, name)
		r.wg.Wait()
	} else {
		r.runRecursive(ctx, name)
	}
	if r.err != nil {
		return r.err
	}
	return nil
}

func (r *Runner) runRecursive(ctx context.Context, name string) {
	defer func() {
		if r.parallel {
			r.wg.Done()
		}
	}()

	// Early check: if already done, skip
	r.mu.Lock()
	if r.done[name] {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()

	task := r.tasksMap[name]

	// Run dependencies
	for _, dep := range task.Deps {
		if _, ok := r.tasksMap[dep]; !ok {
			r.setError(fmt.Errorf("task %s depends on unknown task %s", name, dep))
			return
		}
		if r.parallel {
			r.wg.Add(1)
			go r.runRecursive(ctx, dep)
		} else {
			r.runRecursive(ctx, dep)
		}
	}

	// If parallel, wait until deps finish
	if r.parallel {
		for {
			r.mu.Lock()
			allDone := true
			for _, dep := range task.Deps {
				if !r.done[dep] {
					allDone = false
					break
				}
			}
			r.mu.Unlock()

			if allDone {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// Check again after deps ran
	r.mu.Lock()
	if r.done[name] {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()

	// Parallel worker semaphore
	if r.parallel {
		r.sem <- struct{}{}
		defer func() { <-r.sem }()
	}

	// Execute commands
	for _, cmdStr := range task.Cmds {
		if cmdStr == "" {
			continue
		}
		fmt.Printf("==> task %s: %s\n", name, cmdStr)

		cmd := exec.CommandContext(ctx, "sh", "-c", cmdStr)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		cmd.Dir, _ = os.Getwd()
		if err := cmd.Run(); err != nil {
			r.setError(fmt.Errorf("task %s failed: %w", name, err))
			return
		}
	}

	// Mark done
	r.mu.Lock()
	r.done[name] = true
	r.mu.Unlock()
}

func (r *Runner) setError(err error) {
	r.errOnce.Do(func() {
		r.err = err
	})
}

func main() {
	filePath := flag.String("f", "tasks.json", "tasks json file")
	parallel := flag.Bool("parallel", false, "run independent tasks in parallel when possible")
	maxWorkers := flag.Int("jobs", 4, "max parallel tasks (when --parallel)")
	timeoutSec := flag.Int("timeout", 0, "timeout in seconds for the whole run (0 = no timeout)")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		fmt.Println("Uage: task-runner [flags] <task-name>")
		flag.PrintDefaults()
		os.Exit(1)
	}
	taskName := args[0]

	absPath, _ := filepath.Abs(*filePath)
	data, err := os.ReadFile(absPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to read %s: %v\n", absPath, err)
		os.Exit(2)
	}

	var tf TasksFile
	if err := json.Unmarshal(data, &tf); err != nil {
		fmt.Fprintf(os.Stderr, "invalid JSON: %v\n", err)
		os.Exit(3)
	}

	names := map[string]bool{}
	for _, t := range tf.Tasks {
		if t.Name == "" {
			fmt.Fprintln(os.Stderr, "empty task name found")
			os.Exit(3)
		}
		if names[t.Name] {
			fmt.Fprintf(os.Stderr, "duplicate task name: %s\n", t.Name)
			os.Exit(3)
		}
		names[t.Name] = true
	}

	r := NewRunner(tf.Tasks, *parallel, *maxWorkers)

	var ctx context.Context
	var cancel context.CancelFunc
	if *timeoutSec > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(*timeoutSec)*time.Second)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()

	if err := r.Run(ctx, taskName); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintf(os.Stderr, "run timed out\n")
		} else {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		os.Exit(4)
	}
	fmt.Println("All done.")
}
