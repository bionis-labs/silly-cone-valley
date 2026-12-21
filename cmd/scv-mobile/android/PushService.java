package com.wails.app;

import com.google.firebase.messaging.FirebaseMessagingService;
import com.google.firebase.messaging.RemoteMessage;

public class PushService extends FirebaseMessagingService {
    @Override
    public void onCreate() {
        super.onCreate();
        PushTarget.start(this);
    }

    @Override
    public void onNewToken(String token) {
        PushTarget.keep(this, token);
    }

    @Override
    public void onMessageReceived(RemoteMessage message) {
        PushTarget.post(this, message.getData());
    }
}
