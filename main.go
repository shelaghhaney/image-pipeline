// Command pipeline runs the image processing pipeline.
//
// Usage:
//
//	pipeline [flags]
//
// Flags:
//
//	-input    path to the directory containing source images (default: images/input)
//	-output   path to the directory where processed images are written (default: images/output)
//	-width    maximum output width in pixels (default: 500)
//	-height   maximum output height in pixels (default: 500)
//	-workers  number of concurrent resize goroutines (default: 4)
//	-seq      disable goroutines and run the pipeline sequentially
//	-log      path to a log file; logs are always written to stdout as well
//
// The pipeline preserves the aspect ratio of each source image.  If both
// -width and -height are specified, the image is scaled to fit within that
// bounding box without distortion.
//
// Examples:
//
//	# Run with goroutines enabled (default)
//	pipeline -input images/input -output images/output
//
//	# Run sequentially (no goroutines)
//	pipeline -seq -input images/input -output images/output
//
//	# Custom size and worker count
//	pipeline -width 800 -height 600 -workers 8
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"text/tabwriter"
	"time"

	"github.com/student/image-pipeline/internal/imageproc"
)

func main() {
	// ---- command-line flags ------------------------------------------------
	inputDir  := flag.String("input",   "images/input",  "directory containing source images")
	outputDir := flag.String("output",  "images/output", "directory for processed images")
	maxWidth  := flag.Int("width",   500, "maximum output width in pixels")
	maxHeight := flag.Int("height",  500, "maximum output height in pixels")
	workers   := flag.Int("workers", 4,   "number of concurrent resize goroutines")
	sequential := flag.Bool("seq", false, "run pipeline sequentially (no goroutines)")
	logFile   := flag.String("log", "",  "optional log file path (logs also go to stdout)")
	flag.Parse()

	// ---- logging setup -----------------------------------------------------
	setupLogger(*logFile)

	log.Println("=== Image Processing Pipeline ===")
	log.Printf("Input  : %s", *inputDir)
	log.Printf("Output : %s", *outputDir)
	log.Printf("Bound  : %dx%d px (aspect ratio preserved)", *maxWidth, *maxHeight)
	if *sequential {
		log.Println("Mode   : sequential (goroutines disabled)")
	} else {
		log.Printf("Mode   : concurrent (%d resize workers)", *workers)
	}
	log.Println()

	// ---- validate input and output paths -----------------------------------
	if err := imageproc.ValidateInputDir(*inputDir); err != nil {
		log.Fatalf("Input validation failed: %v\n\nPlease ensure the directory exists and contains .jpg or .png files.", err)
	}
	if err := imageproc.ValidateOutputDir(*outputDir); err != nil {
		log.Fatalf("Output validation failed: %v\n\nPlease check that the path is writable.", err)
	}

	// ---- run the pipeline --------------------------------------------------
	opts := imageproc.ResizeOptions{
		MaxWidth:      *maxWidth,
		MaxHeight:     *maxHeight,
		Workers:       *workers,
		UseGoroutines: !*sequential,
	}

	start := time.Now()
	results, pipelineDur, err := imageproc.RunPipeline(*inputDir, *outputDir, opts)
	wallClock := time.Since(start)

	if err != nil {
		log.Fatalf("Pipeline failed: %v", err)
	}

	// ---- print results summary ---------------------------------------------
	log.Println()
	log.Println("=== Results ===")
	printSummary(results, pipelineDur, wallClock)
}

// setupLogger configures the standard logger.  If logPath is non-empty, log
// output is tee'd to that file in addition to stdout.
func setupLogger(logPath string) {
	log.SetFlags(log.Ltime | log.Lmicroseconds)
	if logPath == "" {
		return
	}
	if err := os.MkdirAll("logs", 0o755); err != nil {
		log.Printf("Warning: could not create logs directory: %v", err)
		return
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Printf("Warning: could not open log file %q: %v", logPath, err)
		return
	}
	log.SetOutput(io.MultiWriter(os.Stdout, f))
}

// printSummary writes a formatted table of per-image results to stdout.
func printSummary(results []imageproc.Result, pipelineDur, wallClock time.Duration) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "STATUS\tINPUT\tOUTPUT\tSAVE TIME")
	fmt.Fprintln(w, "------\t-----\t------\t---------")

	ok, failed := 0, 0
	for _, r := range results {
		status := "OK"
		outPath := r.OutputPath
		saveTime := r.Duration.Round(time.Millisecond).String()
		if r.Err != nil {
			status = "FAIL"
			outPath = r.Err.Error()
			saveTime = "-"
			failed++
		} else {
			ok++
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", status, shortName(r.InputPath), shortName(outPath), saveTime)
	}
	w.Flush()

	fmt.Println()
	fmt.Printf("Processed : %d images (%d ok, %d failed)\n", len(results), ok, failed)
	fmt.Printf("Pipeline  : %s\n", pipelineDur.Round(time.Millisecond))
	fmt.Printf("Wall clock: %s\n", wallClock.Round(time.Millisecond))
}

// shortName returns only the last two path components of p for readability.
func shortName(p string) string {
	if p == "" {
		return "-"
	}
	// Walk backwards to find the second slash.
	slashes := 0
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			slashes++
			if slashes == 2 {
				return p[i+1:]
			}
		}
	}
	return p
}
