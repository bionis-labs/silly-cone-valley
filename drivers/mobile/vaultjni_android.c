#include "vaultjni_android.h"

#include <stdlib.h>
#include <string.h>

static JavaVM* vaultVM;
static jobject vaultObject;

void vaultSet(JNIEnv* env, jobject vault) {
    jobject previous = vaultObject;
    (*env)->GetJavaVM(env, &vaultVM);
    vaultObject = (*env)->NewGlobalRef(env, vault);
    if (previous != NULL) {
        (*env)->DeleteGlobalRef(env, previous);
    }
}

static char* vaultText(JNIEnv* env, jstring text) {
    if (text == NULL) {
        return NULL;
    }
    const char* chars = (*env)->GetStringUTFChars(env, text, NULL);
    if (chars == NULL) {
        return NULL;
    }
    char* copy = strdup(chars);
    (*env)->ReleaseStringUTFChars(env, text, chars);
    return copy;
}

char* vaultCall(const char* name, const char* a, const char* b, const char* c) {
    if (vaultVM == NULL || vaultObject == NULL) {
        return NULL;
    }
    JNIEnv* env = NULL;
    int detach = 0;
    jint state = (*vaultVM)->GetEnv(vaultVM, (void**)&env, JNI_VERSION_1_6);
    if (state == JNI_EDETACHED) {
        if ((*vaultVM)->AttachCurrentThread(vaultVM, &env, NULL) != JNI_OK) {
            return NULL;
        }
        detach = 1;
    } else if (state != JNI_OK) {
        return NULL;
    }

    const char* args[3] = {a, b, c};
    int count = (a != NULL) + (b != NULL) + (c != NULL);
    char signature[128] = "(";
    for (int i = 0; i < count; i++) {
        strcat(signature, "Ljava/lang/String;");
    }
    strcat(signature, ")Ljava/lang/String;");

    char* result = NULL;
    jclass cls = (*env)->GetObjectClass(env, vaultObject);
    jmethodID method = (*env)->GetMethodID(env, cls, name, signature);
    if (method == NULL) {
        (*env)->ExceptionClear(env);
    } else {
        jvalue values[3];
        for (int i = 0; i < count; i++) {
            values[i].l = (*env)->NewStringUTF(env, args[i]);
        }
        jstring reply = (jstring)(*env)->CallObjectMethodA(env, vaultObject, method, values);
        if ((*env)->ExceptionCheck(env)) {
            (*env)->ExceptionClear(env);
        } else {
            result = vaultText(env, reply);
        }
        if (reply != NULL) {
            (*env)->DeleteLocalRef(env, reply);
        }
        for (int i = 0; i < count; i++) {
            if (values[i].l != NULL) {
                (*env)->DeleteLocalRef(env, values[i].l);
            }
        }
    }
    (*env)->DeleteLocalRef(env, cls);
    if (detach) {
        (*vaultVM)->DetachCurrentThread(vaultVM);
    }
    return result;
}
