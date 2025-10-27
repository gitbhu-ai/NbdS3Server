# How to Download This Code

## From Replit

If you're viewing this on Replit, here are the easiest ways to download the code:

### Method 1: Download ZIP (Easiest)

1. Click the three dots menu (⋮) in the file browser
2. Select "Download as ZIP"
3. Extract the ZIP file on your computer

### Method 2: Clone via Git

If you have git access to this Repl:

```bash
# On your Mac terminal
git clone <your-repl-git-url>
cd nbd-server
```

### Method 3: Manual Download

If the above don't work, manually copy these files to your computer:

**Required files:**
- `main.go`
- `backend/s3backend.go`
- `config/config.go`
- `server/exportmanager.go`
- `server/dynamic.go`
- `go.mod`
- `go.sum`
- `README.md`
- `TESTING.md`

**Optional but recommended:**
- `.gitignore`
- `.env.example`
- `replit.md`

## What You Need on Your Mac

1. **Go 1.24+** - Install from https://golang.org/dl/
   ```bash
   # Verify installation
   go version
   ```

2. **Docker Desktop** - Install from https://www.docker.com/products/docker-desktop/

3. **Git** (optional) - Usually pre-installed on Mac

## Quick Start After Download

```bash
# Navigate to the downloaded directory
cd path/to/nbd-server

# Build the project
go build -o nbd-server .

# Follow TESTING.md for complete testing instructions
```

## Project Structure

```
nbd-server/
├── main.go                 # Server entry point
├── backend/
│   └── s3backend.go       # S3 storage backend
├── config/
│   └── config.go          # Configuration management
├── server/
│   ├── exportmanager.go   # Export management
│   └── dynamic.go         # Dynamic export handling
├── go.mod                 # Go module definition
├── go.sum                 # Dependency checksums
├── README.md              # Main documentation
├── TESTING.md             # Testing guide for macOS
└── .env.example           # Example configuration

```

## Next Steps

1. Download/clone the code
2. Read `README.md` for architecture overview
3. Follow `TESTING.md` for macOS testing with Docker
4. Experiment with multiple exports and persistence!

## Implementation Highlights

This NBD server implements:

✅ **NBD Protocol** - Using `github.com/pojntfx/go-nbd` library  
✅ **S3 Backend** - Custom backend with chunking and caching  
✅ **Arbitrary Exports** - Dynamic export creation on-demand  
✅ **Thread Safety** - Per-chunk locking for concurrent access  
✅ **Flush Semantics** - Proper data persistence guarantees  
✅ **Error Handling** - Transient S3 errors don't poison cache  

## Questions?

Check these resources:
- `README.md` - Architecture and how it works
- `TESTING.md` - Complete testing guide for macOS
- `backend/s3backend.go` - Core storage implementation
- `server/dynamic.go` - Dynamic export handling

## Code Quality

- ✅ Thread-safe concurrent operations
- ✅ Proper error handling and propagation
- ✅ Efficient caching and lazy loading
- ✅ Production-ready concurrency patterns
- ✅ Comprehensive documentation
