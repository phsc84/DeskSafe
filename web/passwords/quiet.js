// Loaded before wasm_exec.js, which would otherwise write what the Go program
// prints to the console: this takes its place and drops it (PSEC-2). A crash
// report could hold parts of the data.
globalThis.fs = {
  constants: { O_WRONLY: -1, O_RDWR: -1, O_CREAT: -1, O_TRUNC: -1, O_APPEND: -1, O_EXCL: -1, O_DIRECTORY: -1 },
  writeSync: (_fd, buf) => buf.length,
  write: (_fd, _buf, _offset, length, _position, done) => done(null, length),
  fsync: (_fd, done) => done(null),
};
