package nbdprotocol

import (
        "encoding/binary"
        "fmt"
        "io"
        "log"
        "net"
)

const (
        NBD_FLAG_FIXED_NEWSTYLE = (1 << 0)
        NBD_FLAG_NO_ZEROES      = (1 << 1)
        
        NBD_FLAG_HAS_FLAGS  = (1 << 0)
        NBD_FLAG_READ_ONLY  = (1 << 1)
        NBD_FLAG_SEND_FLUSH = (1 << 2)
        
        NBD_OPT_EXPORT_NAME = 1
        NBD_OPT_ABORT       = 2
        NBD_OPT_LIST        = 3
        NBD_OPT_GO          = 7
        
        NBD_REP_ACK          = 1
        NBD_REP_SERVER       = 2
        NBD_REP_INFO         = 3
        NBD_REP_ERR_UNSUP    = 0x80000001
        NBD_REP_ERR_INVALID  = 0x80000003
        NBD_REP_ERR_UNKNOWN  = 0x80000006
        
        NBD_INFO_EXPORT = 0
        NBD_INFO_NAME   = 1
        NBD_INFO_BLOCK_SIZE = 3
        
        NBD_CMD_READ  = 0
        NBD_CMD_WRITE = 1
        NBD_CMD_DISC  = 2
        NBD_CMD_FLUSH = 3
        
        NBD_REQUEST_MAGIC = 0x25609513
        NBD_REPLY_MAGIC   = 0x67446698
)

type Backend interface {
        ReadAt(p []byte, off int64) (n int, err error)
        WriteAt(p []byte, off int64) (n int, err error)
        Size() (int64, error)
        Sync() error
}

type ExportLookup func(name string) (Backend, error)

type Server struct {
        lookup ExportLookup
}

func NewServer(lookup ExportLookup) *Server {
        return &Server{lookup: lookup}
}

func (s *Server) Handle(conn net.Conn) error {
        defer conn.Close()
        
        if err := s.handshake(conn); err != nil {
                return fmt.Errorf("handshake failed: %w", err)
        }
        
        return nil
}

func (s *Server) handshake(conn net.Conn) error {
        // Send NBD magic
        magic := []byte("NBDMAGIC")
        if _, err := conn.Write(magic); err != nil {
                return err
        }
        
        // Send option magic
        optionMagic := uint64(0x49484156454F5054) // "IHAVEOPT"
        if err := binary.Write(conn, binary.BigEndian, optionMagic); err != nil {
                return err
        }
        
        // Send server flags
        serverFlags := uint16(NBD_FLAG_FIXED_NEWSTYLE | NBD_FLAG_NO_ZEROES)
        if err := binary.Write(conn, binary.BigEndian, serverFlags); err != nil {
                return err
        }
        
        // Read client flags
        var clientFlags uint32
        if err := binary.Read(conn, binary.BigEndian, &clientFlags); err != nil {
                return err
        }
        
        // Option haggling phase
        var exportName string
        var backend Backend
        var size int64
        
        for {
                var optionMagicRead uint64
                if err := binary.Read(conn, binary.BigEndian, &optionMagicRead); err != nil {
                        return err
                }
                
                if optionMagicRead != 0x49484156454F5054 {
                        return fmt.Errorf("invalid option magic")
                }
                
                var option uint32
                if err := binary.Read(conn, binary.BigEndian, &option); err != nil {
                        return err
                }
                
                var length uint32
                if err := binary.Read(conn, binary.BigEndian, &length); err != nil {
                        return err
                }
                
                data := make([]byte, length)
                if _, err := io.ReadFull(conn, data); err != nil {
                        return err
                }
                
                switch option {
                case NBD_OPT_GO:
                        var success bool
                        exportName, backend, size, success = s.handleOptGo(conn, data)
                        if success {
                                // For NBD_OPT_GO, we already sent all negotiation info
                                // Go directly to transmission phase without legacy preamble
                                return s.transmissionPhase(conn, backend)
                        }
                        
                case NBD_OPT_EXPORT_NAME:
                        exportName = string(data)
                        var err error
                        backend, err = s.lookup(exportName)
                        if err != nil {
                                return err
                        }
                        size, err = backend.Size()
                        if err != nil {
                                return err
                        }
                        log.Printf("Client selected export '%s' via NBD_OPT_EXPORT_NAME (size: %d bytes)", exportName, size)
                        
                        // For old-style EXPORT_NAME, send size and transmission flags
                        if err := binary.Write(conn, binary.BigEndian, uint64(size)); err != nil {
                                return err
                        }
                        transmissionFlags := uint16(NBD_FLAG_HAS_FLAGS | NBD_FLAG_SEND_FLUSH)
                        if err := binary.Write(conn, binary.BigEndian, transmissionFlags); err != nil {
                                return err
                        }
                        
                        // No zero padding because we set NBD_FLAG_NO_ZEROES
                        
                        return s.transmissionPhase(conn, backend)
                        
                case NBD_OPT_ABORT:
                        // Must send ACK before closing
                        if err := s.sendReply(conn, option, NBD_REP_ACK, nil); err != nil {
                                return err
                        }
                        return nil
                        
                case NBD_OPT_LIST:
                        if err := s.sendReply(conn, option, NBD_REP_ACK, nil); err != nil {
                                return err
                        }
                        
                default:
                        s.sendErrorReply(conn, option, NBD_REP_ERR_UNSUP)
                }
        }
}

func (s *Server) handleOptGo(conn net.Conn, data []byte) (string, Backend, int64, bool) {
        if len(data) < 4 {
                s.sendErrorReply(conn, NBD_OPT_GO, NBD_REP_ERR_INVALID)
                return "", nil, 0, false
        }
        
        nameLen := binary.BigEndian.Uint32(data[0:4])
        if len(data) < int(4+nameLen) {
                s.sendErrorReply(conn, NBD_OPT_GO, NBD_REP_ERR_INVALID)
                return "", nil, 0, false
        }
        
        exportName := string(data[4 : 4+nameLen])
        
        backend, err := s.lookup(exportName)
        if err != nil {
                s.sendErrorReply(conn, NBD_OPT_GO, NBD_REP_ERR_UNKNOWN)
                return "", nil, 0, false
        }
        
        size, err := backend.Size()
        if err != nil {
                s.sendErrorReply(conn, NBD_OPT_GO, NBD_REP_ERR_UNKNOWN)
                return "", nil, 0, false
        }
        
        log.Printf("Client requesting export '%s' via NBD_OPT_GO (size: %d bytes)", exportName, size)
        
        // Send export info
        exportInfo := make([]byte, 12)
        binary.BigEndian.PutUint16(exportInfo[0:2], NBD_INFO_EXPORT)
        binary.BigEndian.PutUint64(exportInfo[2:10], uint64(size))
        transmissionFlags := uint16(NBD_FLAG_HAS_FLAGS | NBD_FLAG_SEND_FLUSH)
        binary.BigEndian.PutUint16(exportInfo[10:12], transmissionFlags)
        
        if err := s.sendReply(conn, NBD_OPT_GO, NBD_REP_INFO, exportInfo); err != nil {
                log.Printf("Failed to send INFO reply: %v", err)
                return "", nil, 0, false
        }
        
        // Send ACK to complete negotiation
        if err := s.sendReply(conn, NBD_OPT_GO, NBD_REP_ACK, nil); err != nil {
                log.Printf("Failed to send ACK reply: %v", err)
                return "", nil, 0, false
        }
        
        log.Printf("NBD_OPT_GO negotiation completed successfully for '%s'", exportName)
        return exportName, backend, size, true
}

func (s *Server) sendReply(conn net.Conn, option, replyType uint32, data []byte) error {
        replyMagic := uint64(0x3e889045565a9)
        if err := binary.Write(conn, binary.BigEndian, replyMagic); err != nil {
                return err
        }
        if err := binary.Write(conn, binary.BigEndian, option); err != nil {
                return err
        }
        if err := binary.Write(conn, binary.BigEndian, replyType); err != nil {
                return err
        }
        if err := binary.Write(conn, binary.BigEndian, uint32(len(data))); err != nil {
                return err
        }
        if len(data) > 0 {
                if _, err := conn.Write(data); err != nil {
                        return err
                }
        }
        return nil
}

func (s *Server) sendErrorReply(conn net.Conn, option, errorCode uint32) {
        s.sendReply(conn, option, errorCode, nil)
}

func (s *Server) transmissionPhase(conn net.Conn, backend Backend) error {
        log.Printf("=== ENTERED TRANSMISSION PHASE ===")
        log.Printf("Ready to handle I/O commands from client")
        
        // Transmission phase - handle requests
        for {
                log.Printf("Blocking on read for next command...")
                var requestMagic uint32
                if err := binary.Read(conn, binary.BigEndian, &requestMagic); err != nil {
                        if err == io.EOF {
                                log.Printf("!!! Client closed connection immediately after negotiation (EOF)")
                                log.Printf("This usually means the client failed to setup the local device")
                                log.Printf("On macOS: nbd-client requires NBD kernel module which doesn't exist")
                                log.Printf("Solution: Run nbd-client on native Linux, not macOS")
                        } else {
                                log.Printf("Error reading request magic: %v", err)
                        }
                        return err
                }
                log.Printf("Received request magic: 0x%x (expected 0x%x)", requestMagic, NBD_REQUEST_MAGIC)
                
                if requestMagic != NBD_REQUEST_MAGIC {
                        return fmt.Errorf("invalid request magic: %x", requestMagic)
                }
                
                var flags uint16
                var cmdType uint16
                var handle uint64
                var offset uint64
                var length uint32
                
                if err := binary.Read(conn, binary.BigEndian, &flags); err != nil {
                        return err
                }
                if err := binary.Read(conn, binary.BigEndian, &cmdType); err != nil {
                        return err
                }
                if err := binary.Read(conn, binary.BigEndian, &handle); err != nil {
                        return err
                }
                if err := binary.Read(conn, binary.BigEndian, &offset); err != nil {
                        return err
                }
                if err := binary.Read(conn, binary.BigEndian, &length); err != nil {
                        return err
                }
                
                switch cmdType {
                case NBD_CMD_READ:
                        s.handleRead(conn, backend, handle, offset, length)
                case NBD_CMD_WRITE:
                        s.handleWrite(conn, backend, handle, offset, length)
                case NBD_CMD_FLUSH:
                        s.handleFlush(conn, backend, handle)
                case NBD_CMD_DISC:
                        log.Printf("Client disconnecting")
                        return nil
                default:
                        log.Printf("Unknown command type: %d", cmdType)
                        s.sendErrorResponse(conn, handle, 22) // EINVAL
                }
        }
}

func (s *Server) handleRead(conn net.Conn, backend Backend, handle uint64, offset uint64, length uint32) {
        data := make([]byte, length)
        n, err := backend.ReadAt(data, int64(offset))
        
        // NBD protocol requires exact length or error
        if err != nil || n != int(length) {
                if err != nil && err != io.EOF {
                        log.Printf("Read error at offset %d: %v", offset, err)
                } else {
                        log.Printf("Short read at offset %d: got %d bytes, expected %d", offset, n, length)
                }
                s.sendErrorResponse(conn, handle, 5) // EIO
                return
        }
        
        // Send reply
        if err := binary.Write(conn, binary.BigEndian, uint32(NBD_REPLY_MAGIC)); err != nil {
                log.Printf("Failed to write reply magic: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, uint32(0)); err != nil { // error = 0
                log.Printf("Failed to write reply error code: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, handle); err != nil {
                log.Printf("Failed to write reply handle: %v", err)
                return
        }
        if _, err := conn.Write(data); err != nil {
                log.Printf("Failed to write reply data: %v", err)
                return
        }
}

func (s *Server) handleWrite(conn net.Conn, backend Backend, handle uint64, offset uint64, length uint32) {
        data := make([]byte, length)
        if _, err := io.ReadFull(conn, data); err != nil {
                log.Printf("Failed to read write data: %v", err)
                s.sendErrorResponse(conn, handle, 5)
                return
        }
        
        n, err := backend.WriteAt(data, int64(offset))
        if err != nil || n != int(length) {
                log.Printf("Write error at offset %d: %v", offset, err)
                s.sendErrorResponse(conn, handle, 5)
                return
        }
        
        // Send success reply
        if err := binary.Write(conn, binary.BigEndian, uint32(NBD_REPLY_MAGIC)); err != nil {
                log.Printf("Failed to write reply magic: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, uint32(0)); err != nil {
                log.Printf("Failed to write reply error code: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, handle); err != nil {
                log.Printf("Failed to write reply handle: %v", err)
                return
        }
}

func (s *Server) handleFlush(conn net.Conn, backend Backend, handle uint64) {
        if err := backend.Sync(); err != nil {
                log.Printf("Flush error: %v", err)
                s.sendErrorResponse(conn, handle, 5)
                return
        }
        
        log.Printf("Flush completed successfully")
        
        // Send success reply
        if err := binary.Write(conn, binary.BigEndian, uint32(NBD_REPLY_MAGIC)); err != nil {
                log.Printf("Failed to write reply magic: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, uint32(0)); err != nil {
                log.Printf("Failed to write reply error code: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, handle); err != nil {
                log.Printf("Failed to write reply handle: %v", err)
                return
        }
}

func (s *Server) sendErrorResponse(conn net.Conn, handle uint64, errno uint32) {
        if err := binary.Write(conn, binary.BigEndian, uint32(NBD_REPLY_MAGIC)); err != nil {
                log.Printf("Failed to write error reply magic: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, errno); err != nil {
                log.Printf("Failed to write error reply errno: %v", err)
                return
        }
        if err := binary.Write(conn, binary.BigEndian, handle); err != nil {
                log.Printf("Failed to write error reply handle: %v", err)
                return
        }
}
