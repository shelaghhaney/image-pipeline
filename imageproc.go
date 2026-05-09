// Package imageproc implements a three-stage concurrent image processing pipeline.
//
// The pipeline stages are:
//
//  1. Load   – read image files from an input directory and emit Job values.
//  2. Resize – scale each image to the requested dimensions, preserving aspect ratio.
//  3. Save   – encode each processed image to the output directory.
//
// Each stage communicates through Go channels.  When goroutines are enabled,
// the Resize stage fans out across multiple worker goroutines, shortening
// wall-clock throughput time for large batches.
package imageproc

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ------------------------------------------------------------------
// Job represents one image travelling through the pipeline.
// ------------------------------------------------------------------

// Job holds the file path and decoded pixel data for one image.
type Job struct {
	InputPath  string      // absolute path of the source file
	OutputPath string      // absolute path where the result will be saved
	Image      image.Image // decoded pixel buffer (nil until Load stage completes)
	Err        error       // any error encountered while processing this job
}

// Result is returned by RunPipeline and summarises one completed job.
type Result struct {
	InputPath  string
	OutputPath string
	Duration   time.Duration
	Err        error
}

// ------------------------------------------------------------------
// Load stage
// ------------------------------------------------------------------

// LoadImages reads every supported image file from inputDir and sends
// one Job per file on the returned channel.  The channel is closed when
// all files have been emitted or an unrecoverable directory error occurs.
func LoadImages(inputDir, outputDir string) (<-chan Job, error) {
	entries, err := os.ReadDir(inputDir)
	if err != nil {
		return nil, fmt.Errorf("reading input directory %q: %w", inputDir, err)
	}

	supported := map[string]bool{".jpg": true, ".jpeg": true, ".png": true}
	var paths []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if supported[ext] {
			paths = append(paths, filepath.Join(inputDir, e.Name()))
		}
	}

	if len(paths) == 0 {
		return nil, errors.New("no supported image files (.jpg, .jpeg, .png) found in " + inputDir)
	}

	out := make(chan Job, len(paths))
	go func() {
		defer close(out)
		for _, p := range paths {
			img, err := decodeFile(p)
			if err != nil {
				log.Printf("[load] skipping %s: %v", filepath.Base(p), err)
				out <- Job{InputPath: p, Err: err}
				continue
			}
			outName := replaceExt(filepath.Base(p), ".jpg")
			job := Job{
				InputPath:  p,
				OutputPath: filepath.Join(outputDir, outName),
				Image:      img,
			}
			log.Printf("[load] loaded %s (%dx%d)", filepath.Base(p), img.Bounds().Dx(), img.Bounds().Dy())
			out <- job
		}
	}()
	return out, nil
}

// decodeFile opens a file and decodes it as a JPEG or PNG image.
func decodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening %q: %w", path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decoding %q: %w", path, err)
	}
	return img, nil
}

// ------------------------------------------------------------------
// Resize stage
// ------------------------------------------------------------------

// ResizeOptions controls how images are scaled.
type ResizeOptions struct {
	// MaxWidth / MaxHeight define the bounding box.  The image is scaled
	// so it fits within the box while keeping its original aspect ratio.
	MaxWidth  int
	MaxHeight int
	// Workers is the number of goroutines used when concurrent mode is on.
	// Ignored when UseGoroutines is false.
	Workers int
	// UseGoroutines enables fan-out across multiple goroutines.
	UseGoroutines bool
}

// DefaultResizeOptions returns sensible defaults (500×500, 4 workers, goroutines on).
func DefaultResizeOptions() ResizeOptions {
	return ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 4, UseGoroutines: true}
}

// ResizeImages reads from jobs, resizes each image according to opts, and
// sends the updated Job on the returned channel.
func ResizeImages(jobs <-chan Job, opts ResizeOptions) <-chan Job {
	out := make(chan Job, cap(jobs)+1)

	if opts.UseGoroutines {
		// Fan out: N worker goroutines share the input channel.
		var wg sync.WaitGroup
		workers := opts.Workers
		if workers < 1 {
			workers = 1
		}
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for job := range jobs {
					out <- resizeJob(job, opts)
				}
			}()
		}
		go func() {
			wg.Wait()
			close(out)
		}()
	} else {
		// Sequential: process one job at a time in a single goroutine.
		go func() {
			defer close(out)
			for job := range jobs {
				out <- resizeJob(job, opts)
			}
		}()
	}
	return out
}

// resizeJob scales a single job's image, preserving aspect ratio.
func resizeJob(job Job, opts ResizeOptions) Job {
	if job.Err != nil {
		return job // propagate existing error unchanged
	}

	newW, newH := scaleToFit(job.Image.Bounds().Dx(), job.Image.Bounds().Dy(),
		opts.MaxWidth, opts.MaxHeight)

	resized := resizeImage(job.Image, newW, newH)
	log.Printf("[resize] %s → %dx%d", filepath.Base(job.InputPath), newW, newH)
	job.Image = resized
	return job
}

// scaleToFit computes the largest (w, h) that fits within (maxW, maxH)
// while preserving the original aspect ratio.
func scaleToFit(srcW, srcH, maxW, maxH int) (int, int) {
	if srcW == 0 || srcH == 0 {
		return maxW, maxH
	}
	ratioW := float64(maxW) / float64(srcW)
	ratioH := float64(maxH) / float64(srcH)
	ratio := ratioW
	if ratioH < ratioW {
		ratio = ratioH
	}
	w := int(float64(srcW) * ratio)
	h := int(float64(srcH) * ratio)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

// resizeImage performs bilinear scaling using only the standard library.
func resizeImage(src image.Image, dstW, dstH int) image.Image {
	srcBounds := src.Bounds()
	srcW := srcBounds.Dx()
	srcH := srcBounds.Dy()

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))

	for y := 0; y < dstH; y++ {
		for x := 0; x < dstW; x++ {
			// Map destination pixel back to source coordinates.
			srcX := float64(x) * float64(srcW) / float64(dstW)
			srcY := float64(y) * float64(srcH) / float64(dstH)

			// Integer positions of the four surrounding source pixels.
			x0 := int(srcX)
			y0 := int(srcY)
			x1 := x0 + 1
			y1 := y0 + 1

			// Clamp to source bounds.
			if x1 >= srcW {
				x1 = srcW - 1
			}
			if y1 >= srcH {
				y1 = srcH - 1
			}

			// Fractional parts for bilinear interpolation weights.
			fx := srcX - float64(x0)
			fy := srcY - float64(y0)

			c00 := toRGBA(src.At(srcBounds.Min.X+x0, srcBounds.Min.Y+y0))
			c10 := toRGBA(src.At(srcBounds.Min.X+x1, srcBounds.Min.Y+y0))
			c01 := toRGBA(src.At(srcBounds.Min.X+x0, srcBounds.Min.Y+y1))
			c11 := toRGBA(src.At(srcBounds.Min.X+x1, srcBounds.Min.Y+y1))

			dst.Set(x, y, bilinear(c00, c10, c01, c11, fx, fy))
		}
	}
	return dst
}

// toRGBA converts any color to a normalised [0,1] RGBA float tuple.
func toRGBA(c color.Color) [4]float64 {
	r, g, b, a := c.RGBA() // each in [0, 65535]
	return [4]float64{
		float64(r) / 65535,
		float64(g) / 65535,
		float64(b) / 65535,
		float64(a) / 65535,
	}
}

// bilinear blends four RGBA samples using bilinear interpolation.
func bilinear(c00, c10, c01, c11 [4]float64, fx, fy float64) color.Color {
	blend := func(v00, v10, v01, v11 float64) uint8 {
		v := v00*(1-fx)*(1-fy) + v10*fx*(1-fy) +
			v01*(1-fx)*fy + v11*fx*fy
		if v > 1 {
			v = 1
		}
		return uint8(v * 255)
	}
	return color.RGBA{
		R: blend(c00[0], c10[0], c01[0], c11[0]),
		G: blend(c00[1], c10[1], c01[1], c11[1]),
		B: blend(c00[2], c10[2], c01[2], c11[2]),
		A: blend(c00[3], c10[3], c01[3], c11[3]),
	}
}

// ------------------------------------------------------------------
// Save stage
// ------------------------------------------------------------------

// SaveImages reads processed jobs from resized, writes each image to
// disk as a JPEG, and returns a slice of Result once the channel is drained.
func SaveImages(resized <-chan Job) []Result {
	var results []Result
	for job := range resized {
		start := time.Now()
		if job.Err != nil {
			results = append(results, Result{InputPath: job.InputPath, Err: job.Err})
			continue
		}
		err := saveJPEG(job.OutputPath, job.Image)
		elapsed := time.Since(start)
		if err != nil {
			log.Printf("[save] error writing %s: %v", filepath.Base(job.OutputPath), err)
		} else {
			log.Printf("[save] wrote %s in %s", filepath.Base(job.OutputPath), elapsed.Round(time.Millisecond))
		}
		results = append(results, Result{
			InputPath:  job.InputPath,
			OutputPath: job.OutputPath,
			Duration:   elapsed,
			Err:        err,
		})
	}
	return results
}

// saveJPEG encodes img as a JPEG file at path, creating any missing directories.
func saveJPEG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating output file %q: %w", path, err)
	}
	defer f.Close()

	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		return fmt.Errorf("encoding JPEG %q: %w", path, err)
	}
	return nil
}

// ------------------------------------------------------------------
// Pipeline orchestrator
// ------------------------------------------------------------------

// RunPipeline wires the three stages together and runs the full pipeline.
// It returns a slice of Result (one per input file) and the total wall-clock
// duration.
func RunPipeline(inputDir, outputDir string, opts ResizeOptions) ([]Result, time.Duration, error) {
	start := time.Now()

	jobs, err := LoadImages(inputDir, outputDir)
	if err != nil {
		return nil, 0, err
	}

	resized := ResizeImages(jobs, opts)
	results := SaveImages(resized)

	return results, time.Since(start), nil
}

// ------------------------------------------------------------------
// Utility helpers
// ------------------------------------------------------------------

// replaceExt returns filename with its extension replaced by newExt.
func replaceExt(filename, newExt string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	return base + newExt
}

// ValidateInputDir checks that dir exists and contains at least one
// supported image file without actually reading the pixel data.
func ValidateInputDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("input directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%q is not a directory", dir)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("reading directory %q: %w", dir, err)
	}

	supported := map[string]bool{".jpg": true, ".jpeg": true, ".png": true}
	for _, e := range entries {
		if !e.IsDir() && supported[strings.ToLower(filepath.Ext(e.Name()))] {
			return nil
		}
	}
	return fmt.Errorf("no supported image files (.jpg, .jpeg, .png) found in %q", dir)
}

// ValidateOutputDir checks that outputDir can be created or written to.
func ValidateOutputDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create output directory %q: %w", dir, err)
	}
	// Write a temp file to verify write permissions.
	tmp, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return fmt.Errorf("output directory %q is not writable: %w", dir, err)
	}
	tmp.Close()
	os.Remove(tmp.Name())
	return nil
}

// Declare png import used for PNG decoding via image.Decode registry.
var _ = png.Decode
