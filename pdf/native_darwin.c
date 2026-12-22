#include <CoreGraphics/CoreGraphics.h>
#include <ImageIO/ImageIO.h>
#include <stdlib.h>

static size_t number(CFDictionaryRef from, CFStringRef key) {
  long long value = 0;
  CFNumberRef found = from ? CFDictionaryGetValue(from, key) : NULL;
  if (found) CFNumberGetValue(found, kCFNumberLongLongType, &value);
  return value > 0 ? (size_t)value : 0;
}

// Reads a picture the right way up, as standard colors on white.
unsigned char *readPicture(const void *data, size_t size, size_t most, size_t *width, size_t *height) {
  unsigned char *pixels = NULL;
  CGImageRef image = NULL;
  CFDataRef bytes = CFDataCreateWithBytesNoCopy(NULL, data, (CFIndex)size, kCFAllocatorNull);
  CGImageSourceRef source = bytes ? CGImageSourceCreateWithData(bytes, NULL) : NULL;
  size_t main = source ? CGImageSourceGetPrimaryImageIndex(source) : 0, count = source ? CGImageSourceGetCount(source) : 0;
  // Half a photo, or one page of many, is refused. Otherwise a part would go missing without a word.
  if (count && !(count > 1 && CFEqual(CGImageSourceGetType(source), CFSTR("public.tiff"))) && CGImageSourceGetStatusAtIndex(source, main) == kCGImageStatusComplete) {
    CFDictionaryRef about = CGImageSourceCopyPropertiesAtIndex(source, main, NULL);
    size_t w = number(about, kCGImagePropertyPixelWidth), h = number(about, kCGImagePropertyPixelHeight);
    if (about) CFRelease(about);
    if (w && h && w <= most / h) {
      long long side = (long long)(w > h ? w : h);
      CFNumberRef longest = CFNumberCreate(NULL, kCFNumberLongLongType, &side);
      const void *keys[] = {kCGImageSourceCreateThumbnailFromImageAlways, kCGImageSourceCreateThumbnailWithTransform, kCGImageSourceThumbnailMaxPixelSize};
      const void *values[] = {kCFBooleanTrue, kCFBooleanTrue, longest};
      CFDictionaryRef options = CFDictionaryCreate(NULL, keys, values, 3, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
      image = CGImageSourceCreateThumbnailAtIndex(source, main, options);
      CFRelease(options);
      CFRelease(longest);
    }
  }
  if (image) {
    *width = CGImageGetWidth(image);
    *height = CGImageGetHeight(image);
    pixels = malloc(*width * *height * 4);
    CGColorSpaceRef colors = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGContextRef paper = pixels ? CGBitmapContextCreate(pixels, *width, *height, 8, *width * 4, colors, (uint32_t)kCGImageAlphaNoneSkipLast) : NULL;
    if (paper) {
      CGRect all = CGRectMake(0, 0, *width, *height);
      CGContextSetRGBFillColor(paper, 1, 1, 1, 1);
      CGContextFillRect(paper, all);
      CGContextDrawImage(paper, all, image);
      CGContextRelease(paper);
      for (size_t i = 3; i < *width * *height * 4; i += 4) pixels[i] = 255;
    } else {
      free(pixels);
      pixels = NULL;
    }
    CGColorSpaceRelease(colors);
    CGImageRelease(image);
  }
  if (source) CFRelease(source);
  if (bytes) CFRelease(bytes);
  return pixels;
}
