#pragma once

#include <jni.h>
#include <stdlib.h>

void vaultSet(JNIEnv* env, jobject vault);
char* vaultText(JNIEnv* env, jstring text);
char* vaultCall(const char* name, const char* a, const char* b, const char* c);
