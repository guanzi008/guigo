//go:build linux && !android && cgo && (loong64 || (guigo_gtk3 && (amd64 || arm64)))

#include <dlfcn.h>
#include <stddef.h>
#include "guigo_cups_gtk3_linux.h"

static void *cups_library;
static int (*dests)(void *, void **);
static void (*free_dests)(int, void *);
static void *(*dest_info)(void *, void *);
static void (*free_info)(void *);
static char *(*option)(const char *, int, void *);
static int (*supported)(void *, void *, void *, const char *, const char *);
static void *(*find_default)(void *, void *, void *, const char *);
static void *(*find_supported)(void *, void *, void *, const char *);
static int (*get_count)(void *);
static int (*value_tag)(void *);
static void *(*collection)(void *, int);
static void *(*find_attribute)(void *, const char *, int);
static int (*media_name)(void *, void *, void *, const char *, unsigned, void *);
static int (*integer)(void *, int);
static int (*range)(void *, int, int *);
static char *(*string)(void *, int, void *);
static int (*media_count)(void *, void *, void *, unsigned);
static int (*media_index)(void *, void *, void *, int, unsigned, void *);
static int (*media_default)(void *, void *, void *, unsigned, void *);
static int (*media_size)(void *, void *, void *, int, int, unsigned, void *);

int guigo3CupsLoad(void) {
    cups_library = dlopen("libcups.so.2", RTLD_NOW | RTLD_LOCAL);
    if (!cups_library) return 0;
    dests = dlsym(cups_library, "cupsGetDests2");
    free_dests = dlsym(cups_library, "cupsFreeDests");
    dest_info = dlsym(cups_library, "cupsCopyDestInfo");
    free_info = dlsym(cups_library, "cupsFreeDestInfo");
    option = dlsym(cups_library, "cupsGetOption");
    supported = dlsym(cups_library, "cupsCheckDestSupported");
    find_default = dlsym(cups_library, "cupsFindDestDefault");
    find_supported = dlsym(cups_library, "cupsFindDestSupported");
    get_count = dlsym(cups_library, "ippGetCount");
    value_tag = dlsym(cups_library, "ippGetValueTag");
    collection = dlsym(cups_library, "ippGetCollection");
    find_attribute = dlsym(cups_library, "ippFindAttribute");
    media_name = dlsym(cups_library, "cupsGetDestMediaByName");
    integer = dlsym(cups_library, "ippGetInteger");
    range = dlsym(cups_library, "ippGetRange");
    string = dlsym(cups_library, "ippGetString");
    media_count = dlsym(cups_library, "cupsGetDestMediaCount");
    media_index = dlsym(cups_library, "cupsGetDestMediaByIndex");
    media_default = dlsym(cups_library, "cupsGetDestMediaDefault");
    media_size = dlsym(cups_library, "cupsGetDestMediaBySize");
    if (!dests || !free_dests || !dest_info || !free_info || !option || !supported ||
        !find_default || !find_supported || !integer || !range || !string ||
        !get_count || !value_tag || !collection || !find_attribute || !media_name ||
        !media_count || !media_index || !media_default || !media_size) {
        dlclose(cups_library);
        cups_library = NULL;
        return 0;
    }
    return 1;
}

int guigo3CupsDests(void **destinations) { return dests(NULL, destinations); }
void guigo3CupsFreeDests(int count, void *destinations) { free_dests(count, destinations); }
uintptr_t guigo3CupsInfo(void *destination) { return (uintptr_t)dest_info(NULL, destination); }
void guigo3CupsFreeInfo(uintptr_t info) { free_info((void *)info); }
char *guigo3CupsOption(char *name, int count, uintptr_t options) { return option(name, count, (void *)options); }
int guigo3CupsSupported(void *destination, uintptr_t info, char *name, char *value) { return supported(NULL, destination, (void *)info, name, value); }
uintptr_t guigo3CupsFind(void *destination, uintptr_t info, char *name, int support) {
    return (uintptr_t)(support ? find_supported(NULL, destination, (void *)info, name) : find_default(NULL, destination, (void *)info, name));
}
int guigo3CupsCount(uintptr_t attribute) { return get_count((void *)attribute); }
int guigo3CupsValueTag(uintptr_t attribute) { return value_tag((void *)attribute); }
uintptr_t guigo3CupsCollection(uintptr_t attribute, int index) { return (uintptr_t)collection((void *)attribute, index); }
uintptr_t guigo3CupsFindAttribute(uintptr_t item, char *name, int tag) { return (uintptr_t)find_attribute((void *)item, name, tag); }
int guigo3CupsMediaName(void *destination, uintptr_t info, char *name, unsigned flags, void *media) { return media_name(NULL, destination, (void *)info, name, flags, media); }
int guigo3CupsInteger(uintptr_t attribute, int index) { return integer((void *)attribute, index); }
int guigo3CupsRange(uintptr_t attribute, int index, int *upper) { return range((void *)attribute, index, upper); }
char *guigo3CupsString(uintptr_t attribute, int index) { return string((void *)attribute, index, NULL); }
int guigo3CupsMediaCount(void *destination, uintptr_t info, unsigned flags) { return media_count(NULL, destination, (void *)info, flags); }
int guigo3CupsMediaIndex(void *destination, uintptr_t info, int index, unsigned flags, void *media) { return media_index(NULL, destination, (void *)info, index, flags, media); }
int guigo3CupsMediaDefault(void *destination, uintptr_t info, unsigned flags, void *media) { return media_default(NULL, destination, (void *)info, flags, media); }
int guigo3CupsMediaSize(void *destination, uintptr_t info, int width, int height, unsigned flags, void *media) { return media_size(NULL, destination, (void *)info, width, height, flags, media); }
