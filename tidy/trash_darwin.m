#import <Foundation/Foundation.h>

char *trashFile(const char *path) {
  @autoreleasepool {
    NSError *error = nil;
    NSURL *file = [NSURL fileURLWithFileSystemRepresentation:path isDirectory:NO relativeToURL:nil];
    if ([[NSFileManager defaultManager] trashItemAtURL:file resultingItemURL:nil error:&error]) {
      return NULL;
    }
    const char *message = error.localizedDescription.UTF8String;
    return strdup(message ? message : "It could not be moved to the Trash.");
  }
}
