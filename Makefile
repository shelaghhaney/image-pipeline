# Makefile for the image-processing pipeline project.
# Targets mirror the assignment requirements:
#   make gen      – generate synthetic input images
#   make build    – compile the pipeline binary
#   make run      – run the pipeline with goroutines (concurrent mode)
#   make run-seq  – run the pipeline without goroutines (sequential mode)
#   make test     – run all unit tests
#   make bench    – run all benchmarks (Monte Carlo throughput comparison)
#   make cover    – generate an HTML coverage report
#   make vet      – run go vet
#   make clean    – remove build artefacts and output images

BINARY    := pipeline
BUILD_DIR := build
INPUT_DIR := images/input
OUTPUT_DIR:= images/output
LOG_FILE  := logs/pipeline.log
WORKERS   := 4
WIDTH     := 500
HEIGHT    := 500

.PHONY: all gen build run run-seq test bench cover vet clean

all: gen build test run

# Generate synthetic sample images.
gen:
	@echo ">>> Generating sample input images..."
	@mkdir -p $(INPUT_DIR) $(OUTPUT_DIR) logs
	go run scripts/gen_images.go

# Build the pipeline binary.
build:
	@echo ">>> Building $(BINARY)..."
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/pipeline

# Run the pipeline in concurrent (goroutine) mode.
run: build
	@echo ">>> Running pipeline (concurrent, $(WORKERS) workers)..."
	@mkdir -p $(OUTPUT_DIR) logs
	./$(BUILD_DIR)/$(BINARY) \
		-input  $(INPUT_DIR)  \
		-output $(OUTPUT_DIR) \
		-width  $(WIDTH)      \
		-height $(HEIGHT)     \
		-workers $(WORKERS)   \
		-log $(LOG_FILE)

# Run the pipeline sequentially (no goroutines).
run-seq: build
	@echo ">>> Running pipeline (sequential – no goroutines)..."
	@mkdir -p $(OUTPUT_DIR) logs
	./$(BUILD_DIR)/$(BINARY) \
		-input  $(INPUT_DIR)  \
		-output $(OUTPUT_DIR) \
		-width  $(WIDTH)      \
		-height $(HEIGHT)     \
		-seq                  \
		-log $(LOG_FILE)

# Run all unit tests with the race detector.
test:
	@echo ">>> Running unit tests..."
	go test -race -v ./...

# Run all benchmarks (includes Monte Carlo throughput comparison).
bench:
	@echo ">>> Running benchmarks..."
	go test -bench=. -benchmem -benchtime=3x ./internal/imageproc/

# Generate an HTML coverage report and open it in the browser.
cover:
	@echo ">>> Generating coverage report..."
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report written to coverage.html"

# Run go vet to catch common mistakes.
vet:
	go vet ./...

# Remove generated artefacts.
clean:
	@echo ">>> Cleaning..."
	rm -rf $(BUILD_DIR) coverage.out coverage.html
	rm -f  $(OUTPUT_DIR)/*.jpg
	rm -f  $(INPUT_DIR)/*.png $(INPUT_DIR)/*.jpg
