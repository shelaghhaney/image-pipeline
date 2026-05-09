package imageproc_test

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/student/image-pipeline/internal/imageproc"
)

// ------------------------------------------------------------------ helpers

// makeSolidImage returns an in-memory image of the requested size and colour.
func makeSolidImage(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

// writePNG saves img as a PNG file at path and fails the test on error.
func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("creating test PNG %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encoding test PNG %s: %v", path, err)
	}
}

// writeJPEG saves img as a JPEG file at path and fails the test on error.
func writeJPEG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("creating test JPEG %s: %v", path, err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatalf("encoding test JPEG %s: %v", path, err)
	}
}

// tempDirs creates a temp input and output directory and registers cleanup.
func tempDirs(t *testing.T) (inputDir, outputDir string) {
	t.Helper()
	root := t.TempDir()
	inputDir = filepath.Join(root, "input")
	outputDir = filepath.Join(root, "output")
	if err := os.MkdirAll(inputDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return inputDir, outputDir
}

// ------------------------------------------------------------------ ValidateInputDir

func TestValidateInputDir_MissingDir(t *testing.T) {
	err := imageproc.ValidateInputDir("/nonexistent/path/abc")
	if err == nil {
		t.Fatal("expected error for missing directory, got nil")
	}
}

func TestValidateInputDir_NotADirectory(t *testing.T) {
	f, err := os.CreateTemp("", "not-a-dir-*")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	if err := imageproc.ValidateInputDir(f.Name()); err == nil {
		t.Fatal("expected error when path is a file, not a directory")
	}
}

func TestValidateInputDir_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	if err := imageproc.ValidateInputDir(dir); err == nil {
		t.Fatal("expected error for directory with no images")
	}
}

func TestValidateInputDir_WithImages(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "sample.png"), makeSolidImage(10, 10, color.RGBA{255, 0, 0, 255}))

	if err := imageproc.ValidateInputDir(dir); err != nil {
		t.Fatalf("unexpected error for valid directory: %v", err)
	}
}

func TestValidateInputDir_IgnoresNonImageFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("hello"), 0o644)

	if err := imageproc.ValidateInputDir(dir); err == nil {
		t.Fatal("expected error when directory contains only non-image files")
	}
}

// ------------------------------------------------------------------ ValidateOutputDir

func TestValidateOutputDir_CreatesDir(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "new", "nested", "output")

	if err := imageproc.ValidateOutputDir(out); err != nil {
		t.Fatalf("unexpected error creating output dir: %v", err)
	}
	info, err := os.Stat(out)
	if err != nil || !info.IsDir() {
		t.Fatal("output directory was not created")
	}
}

// ------------------------------------------------------------------ LoadImages

func TestLoadImages_ValidPNG(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	writePNG(t, filepath.Join(inputDir, "blue.png"), makeSolidImage(20, 20, color.RGBA{0, 0, 255, 255}))

	ch, err := imageproc.LoadImages(inputDir, outputDir)
	if err != nil {
		t.Fatalf("LoadImages returned error: %v", err)
	}

	var jobs []imageproc.Job
	for j := range ch {
		jobs = append(jobs, j)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Err != nil {
		t.Fatalf("unexpected job error: %v", jobs[0].Err)
	}
	if jobs[0].Image == nil {
		t.Fatal("job.Image should not be nil")
	}
}

func TestLoadImages_ValidJPEG(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	writeJPEG(t, filepath.Join(inputDir, "red.jpg"), makeSolidImage(30, 30, color.RGBA{255, 0, 0, 255}))

	ch, err := imageproc.LoadImages(inputDir, outputDir)
	if err != nil {
		t.Fatalf("LoadImages returned error: %v", err)
	}
	count := 0
	for j := range ch {
		if j.Err == nil {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 successful job, got %d", count)
	}
}

func TestLoadImages_EmptyDir(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	_, err := imageproc.LoadImages(inputDir, outputDir)
	if err == nil {
		t.Fatal("expected error for empty input directory")
	}
}

func TestLoadImages_CorruptFile(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	// Write garbage data with a .jpg extension.
	os.WriteFile(filepath.Join(inputDir, "corrupt.jpg"), []byte("not an image"), 0o644)

	ch, err := imageproc.LoadImages(inputDir, outputDir)
	if err != nil {
		t.Fatalf("LoadImages should succeed even with a corrupt file: %v", err)
	}
	var jobs []imageproc.Job
	for j := range ch {
		jobs = append(jobs, j)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job (with error), got %d", len(jobs))
	}
	if jobs[0].Err == nil {
		t.Fatal("expected job to carry an error for corrupt input")
	}
}

// ------------------------------------------------------------------ ResizeImages (sequential)

func TestResizeImages_Sequential_PreservesAspectRatio(t *testing.T) {
	// Source: 800×400 (2:1 ratio). Bound to 500×500.
	// Expected output: 500×250.
	src := makeSolidImage(800, 400, color.RGBA{100, 200, 100, 255})
	in := make(chan imageproc.Job, 1)
	in <- imageproc.Job{InputPath: "test.png", OutputPath: "out/test.jpg", Image: src}
	close(in)

	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}
	out := imageproc.ResizeImages(in, opts)

	job := <-out
	if job.Err != nil {
		t.Fatalf("unexpected error: %v", job.Err)
	}
	b := job.Image.Bounds()
	if b.Dx() != 500 || b.Dy() != 250 {
		t.Errorf("expected 500×250, got %d×%d", b.Dx(), b.Dy())
	}
}

func TestResizeImages_Sequential_TallImage(t *testing.T) {
	// Source: 400×800 (1:2 ratio). Bound to 500×500.
	// Expected output: 250×500.
	src := makeSolidImage(400, 800, color.RGBA{50, 50, 200, 255})
	in := make(chan imageproc.Job, 1)
	in <- imageproc.Job{InputPath: "tall.png", OutputPath: "out/tall.jpg", Image: src}
	close(in)

	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}
	out := imageproc.ResizeImages(in, opts)

	job := <-out
	b := job.Image.Bounds()
	if b.Dx() != 250 || b.Dy() != 500 {
		t.Errorf("expected 250×500, got %d×%d", b.Dx(), b.Dy())
	}
}

func TestResizeImages_Sequential_SquareImage(t *testing.T) {
	// Source: 1000×1000. Bound to 500×500. Expected: 500×500.
	src := makeSolidImage(1000, 1000, color.RGBA{200, 200, 200, 255})
	in := make(chan imageproc.Job, 1)
	in <- imageproc.Job{InputPath: "square.png", OutputPath: "out/square.jpg", Image: src}
	close(in)

	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}
	out := imageproc.ResizeImages(in, opts)

	job := <-out
	b := job.Image.Bounds()
	if b.Dx() != 500 || b.Dy() != 500 {
		t.Errorf("expected 500×500, got %d×%d", b.Dx(), b.Dy())
	}
}

func TestResizeImages_Sequential_ErrorJobPassthrough(t *testing.T) {
	// A job carrying an error should pass through unchanged.
	in := make(chan imageproc.Job, 1)
	in <- imageproc.Job{InputPath: "bad.jpg", Err: os.ErrNotExist}
	close(in)

	opts := imageproc.ResizeOptions{MaxWidth: 200, MaxHeight: 200, UseGoroutines: false}
	out := imageproc.ResizeImages(in, opts)

	job := <-out
	if job.Err == nil {
		t.Fatal("expected error to be propagated, got nil")
	}
}

// ------------------------------------------------------------------ ResizeImages (concurrent)

func TestResizeImages_Concurrent_MultipleImages(t *testing.T) {
	const count = 8
	in := make(chan imageproc.Job, count)
	for i := 0; i < count; i++ {
		in <- imageproc.Job{
			InputPath:  "img.png",
			OutputPath: "out/img.jpg",
			Image:      makeSolidImage(640, 480, color.RGBA{uint8(i * 30), 128, 200, 255}),
		}
	}
	close(in)

	opts := imageproc.ResizeOptions{MaxWidth: 200, MaxHeight: 200, Workers: 4, UseGoroutines: true}
	out := imageproc.ResizeImages(in, opts)

	received := 0
	for job := range out {
		if job.Err != nil {
			t.Errorf("unexpected error: %v", job.Err)
		}
		received++
	}
	if received != count {
		t.Errorf("expected %d results, got %d", count, received)
	}
}

// ------------------------------------------------------------------ RunPipeline (end-to-end)

func TestRunPipeline_Sequential(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	writePNG(t, filepath.Join(inputDir, "a.png"), makeSolidImage(800, 600, color.RGBA{255, 165, 0, 255}))
	writePNG(t, filepath.Join(inputDir, "b.png"), makeSolidImage(400, 300, color.RGBA{0, 128, 255, 255}))

	opts := imageproc.ResizeOptions{MaxWidth: 300, MaxHeight: 300, UseGoroutines: false}
	results, dur, err := imageproc.RunPipeline(inputDir, outputDir, opts)

	if err != nil {
		t.Fatalf("RunPipeline error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Err != nil {
			t.Errorf("result error: %v", r.Err)
		}
		if _, err := os.Stat(r.OutputPath); err != nil {
			t.Errorf("output file not found: %s", r.OutputPath)
		}
	}
	if dur <= 0 {
		t.Error("expected positive pipeline duration")
	}
}

func TestRunPipeline_Concurrent(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	writePNG(t, filepath.Join(inputDir, "c.png"), makeSolidImage(1200, 800, color.RGBA{200, 50, 50, 255}))
	writePNG(t, filepath.Join(inputDir, "d.png"), makeSolidImage(900, 600, color.RGBA{50, 200, 50, 255}))

	opts := imageproc.ResizeOptions{MaxWidth: 400, MaxHeight: 400, Workers: 4, UseGoroutines: true}
	results, _, err := imageproc.RunPipeline(inputDir, outputDir, opts)

	if err != nil {
		t.Fatalf("RunPipeline error: %v", err)
	}
	for _, r := range results {
		if r.Err != nil {
			t.Errorf("result error: %v", r.Err)
		}
	}
}

func TestRunPipeline_EmptyDir(t *testing.T) {
	inputDir, outputDir := tempDirs(t)
	opts := imageproc.DefaultResizeOptions()
	_, _, err := imageproc.RunPipeline(inputDir, outputDir, opts)
	if err == nil {
		t.Fatal("expected error for empty input directory")
	}
}

// ------------------------------------------------------------------ Benchmarks

// benchmarkPipeline runs the full pipeline over benchSize synthetic images
// and is reused by both the sequential and concurrent benchmark variants.
func benchmarkPipeline(b *testing.B, opts imageproc.ResizeOptions, benchSize int) {
	b.Helper()
	inputDir := b.TempDir()
	outputDir := b.TempDir()

	// Create synthetic test images once before the timed loop.
	colours := []color.RGBA{
		{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255},
		{255, 0, 255, 255}, {0, 255, 255, 255}, {128, 64, 32, 255}, {200, 100, 50, 255},
	}
	for i := 0; i < benchSize; i++ {
		c := colours[i%len(colours)]
		name := filepath.Join(inputDir, filepath.Base(b.Name())+"-"+string(rune('0'+i))+".png")
		f, _ := os.Create(name)
		png.Encode(f, makeSolidImage(800+i*10, 600+i*10, c))
		f.Close()
	}

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		// Clear output dir between runs.
		os.RemoveAll(outputDir)
		os.MkdirAll(outputDir, 0o755)

		_, dur, err := imageproc.RunPipeline(inputDir, outputDir, opts)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(dur.Milliseconds()), "ms/pipeline")
	}
}

// BenchmarkPipeline_Sequential measures throughput with no goroutines.
func BenchmarkPipeline_Sequential(b *testing.B) {
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}
	benchmarkPipeline(b, opts, 4)
}

// BenchmarkPipeline_Concurrent_2Workers measures throughput with 2 resize workers.
func BenchmarkPipeline_Concurrent_2Workers(b *testing.B) {
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 2, UseGoroutines: true}
	benchmarkPipeline(b, opts, 4)
}

// BenchmarkPipeline_Concurrent_4Workers measures throughput with 4 resize workers.
func BenchmarkPipeline_Concurrent_4Workers(b *testing.B) {
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 4, UseGoroutines: true}
	benchmarkPipeline(b, opts, 4)
}

// BenchmarkPipeline_Concurrent_8Workers measures throughput with 8 resize workers.
func BenchmarkPipeline_Concurrent_8Workers(b *testing.B) {
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 8, UseGoroutines: true}
	benchmarkPipeline(b, opts, 4)
}

// BenchmarkPipeline_LargeBatch_Sequential benchmarks a larger 8-image batch sequentially.
func BenchmarkPipeline_LargeBatch_Sequential(b *testing.B) {
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}
	benchmarkPipeline(b, opts, 8)
}

// BenchmarkPipeline_LargeBatch_Concurrent benchmarks a larger 8-image batch concurrently.
func BenchmarkPipeline_LargeBatch_Concurrent(b *testing.B) {
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 4, UseGoroutines: true}
	benchmarkPipeline(b, opts, 8)
}

// BenchmarkResizeOnly_Sequential isolates the resize stage without I/O.
func BenchmarkResizeOnly_Sequential(b *testing.B) {
	src := makeSolidImage(1920, 1080, color.RGBA{100, 150, 200, 255})
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		in := make(chan imageproc.Job, 1)
		in <- imageproc.Job{InputPath: "bench.png", OutputPath: "out.jpg", Image: src}
		close(in)
		for range imageproc.ResizeImages(in, opts) {
		}
	}
	b.ReportMetric(float64(b.Elapsed().Milliseconds())/float64(b.N), "ms/image")
}

// BenchmarkResizeOnly_Concurrent isolates the resize stage without I/O.
func BenchmarkResizeOnly_Concurrent(b *testing.B) {
	src := makeSolidImage(1920, 1080, color.RGBA{100, 150, 200, 255})
	opts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 4, UseGoroutines: true}

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		in := make(chan imageproc.Job, 1)
		in <- imageproc.Job{InputPath: "bench.png", OutputPath: "out.jpg", Image: src}
		close(in)
		for range imageproc.ResizeImages(in, opts) {
		}
	}
	b.ReportMetric(float64(b.Elapsed().Milliseconds())/float64(b.N), "ms/image")
}

// BenchmarkMonteCarlo_ThroughputComparison runs both pipeline modes multiple
// times and reports average wall-clock time per run — a simple Monte Carlo
// performance benchmark as required by the assignment.
func BenchmarkMonteCarlo_ThroughputComparison(b *testing.B) {
	const runs = 10
	const images = 4

	inputDir := b.TempDir()
	for i := 0; i < images; i++ {
		name := filepath.Join(inputDir, "mc-"+string(rune('a'+i))+".png")
		f, _ := os.Create(name)
		png.Encode(f, makeSolidImage(800, 600, color.RGBA{uint8(i * 60), 100, 200, 255}))
		f.Close()
	}

	seqOpts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, UseGoroutines: false}
	conOpts := imageproc.ResizeOptions{MaxWidth: 500, MaxHeight: 500, Workers: 4, UseGoroutines: true}

	var seqTotal, conTotal time.Duration

	b.ResetTimer()
	for i := 0; i < runs; i++ {
		outSeq := b.TempDir()
		_, d, err := imageproc.RunPipeline(inputDir, outSeq, seqOpts)
		if err != nil {
			b.Fatal(err)
		}
		seqTotal += d

		outCon := b.TempDir()
		_, d, err = imageproc.RunPipeline(inputDir, outCon, conOpts)
		if err != nil {
			b.Fatal(err)
		}
		conTotal += d
	}

	b.ReportMetric(float64(seqTotal.Milliseconds())/runs, "ms/seq-run")
	b.ReportMetric(float64(conTotal.Milliseconds())/runs, "ms/con-run")
}
