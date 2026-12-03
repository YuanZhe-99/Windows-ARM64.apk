#pragma once

#include <fcntl.h>
#include <sys/stat.h>
#include <direct.h>

inline constexpr int O_ACCMODE = O_RDONLY | O_WRONLY | O_RDWR;
inline constexpr int O_CLOEXEC = _O_NOINHERIT;
#define lseek64 _lseeki64
inline constexpr int S_IRUSR = _S_IREAD;
inline constexpr int S_IWUSR = _S_IWRITE;
inline constexpr int S_IRGRP = _S_IREAD;
inline constexpr int S_IROTH = _S_IREAD;

/// Tests the regular-file bit returned by the Windows CRT.
inline bool S_ISREG(unsigned mode) { return (mode & _S_IFMT) == _S_IFREG; }
/// Tests the directory bit returned by the Windows CRT.
inline bool S_ISDIR(unsigned mode) { return (mode & _S_IFMT) == _S_IFDIR; }

/// Creates an experiment-local cache directory with inherited Windows ACLs.
inline int mkdir(const char* path, int) { return _mkdir(path); }
