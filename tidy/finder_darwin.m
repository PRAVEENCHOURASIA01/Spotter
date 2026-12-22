#import <Foundation/Foundation.h>

static NSURL *location(const char *path) {
  return [NSURL fileURLWithFileSystemRepresentation:path isDirectory:NO relativeToURL:nil];
}

static char *explain(NSError *error, const char *otherwise) {
  const char *message = error.localizedDescription.UTF8String;
  return strdup(message ? message : otherwise);
}

char *trashFile(const char *path) {
  @autoreleasepool {
    NSError *error = nil;
    if ([[NSFileManager defaultManager] trashItemAtURL:location(path) resultingItemURL:nil error:&error]) {
      return NULL;
    }
    return explain(error, "It could not be moved to the Trash.");
  }
}

char *copyFile(const char *from, const char *to) {
  @autoreleasepool {
    NSError *error = nil;
    if ([[NSFileManager defaultManager] copyItemAtURL:location(from) toURL:location(to) error:&error]) {
      return NULL;
    }
    return explain(error, "It could not be copied to the other drive.");
  }
}
