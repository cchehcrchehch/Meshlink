package com.meshlink.app;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.VpnService;
import android.os.Build;
import android.os.ParcelFileDescriptor;

import mobile.Mobile;
import mobile.TunProvider;

public class MeshlinkVpnService extends VpnService implements TunProvider {
    public static final String ACTION_START = "com.meshlink.app.START";
    public static final String ACTION_STOP = "com.meshlink.app.STOP";
    public static final String ACTION_STATUS = "com.meshlink.app.STATUS";
    public static final String ACTION_STOPPED = "com.meshlink.app.STOPPED";
    public static final String EXTRA_NAME = "name";
    public static final String EXTRA_SERVERS = "servers";
    public static final String EXTRA_RELAY = "relay";
    public static final String EXTRA_NETWORK = "network";
    public static final String EXTRA_SECRET = "secret";
    public static final String EXTRA_ADVERTISE = "advertise";
    public static final String EXTRA_STATUS = "status";

    private static final String CHANNEL_ID = "meshlink";
    private static final int NOTIFICATION_ID = 1;

    private volatile Thread worker;
    private volatile boolean running;

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent != null ? intent.getAction() : null;
        if (ACTION_STOP.equals(action)) {
            stopVpn("已断开");
            stopSelf();
            return START_NOT_STICKY;
        }
        if (running) {
            return START_NOT_STICKY;
        }
        startForegroundNotification();
        running = true;

        String name = intent != null ? intent.getStringExtra(EXTRA_NAME) : null;
        String servers = intent != null ? intent.getStringExtra(EXTRA_SERVERS) : null;
        boolean relay = intent != null && intent.getBooleanExtra(EXTRA_RELAY, false);
        String network = intent != null ? intent.getStringExtra(EXTRA_NETWORK) : null;
        String secret = intent != null ? intent.getStringExtra(EXTRA_SECRET) : null;
        String advertise = intent != null ? intent.getStringExtra(EXTRA_ADVERTISE) : null;
        final String config = "{\"name\":\"" + jsonEscape(name)
                + "\",\"servers\":\"" + jsonEscape(servers)
                + "\",\"relay\":" + relay
                + ",\"network_name\":\"" + jsonEscape(network)
                + "\",\"network_secret\":\"" + jsonEscape(secret)
                + "\",\"advertise\":" + jsonArray(advertise)
                + "}";

        worker = new Thread(() -> {
            broadcast(ACTION_STATUS, "连接中…");
            String err = Mobile.run(this, config);
            if (err != null && !err.isEmpty()) {
                broadcast(ACTION_STATUS, "已停止: " + err);
            }
            stopVpn(null);
            stopSelf();
        }, "meshlink-core");
        worker.start();
        return START_NOT_STICKY;
    }

    @Override
    public long establish(String vip4, String vip6, String routes) {
        Builder builder = new Builder();
        builder.setSession("Meshlink");
        builder.addAddress(vip4, 24);
        if (vip6 != null && !vip6.isEmpty()) {
            builder.addAddress(vip6, 64);
        }
        builder.addRoute("10.42.0.0", 24);
        builder.addRoute("fd42::", 64);
        if (routes != null) {
            for (String cidr : routes.split(",")) {
                cidr = cidr.trim();
                String[] parts = cidr.split("/");
                if (parts.length != 2) {
                    continue;
                }
                try {
                    builder.addRoute(parts[0], Integer.parseInt(parts[1]));
                } catch (NumberFormatException ignored) {
                }
            }
        }
        builder.setMtu(1400);

        ParcelFileDescriptor pfd = builder.establish();
        if (pfd == null) {
            broadcast(ACTION_STATUS, "VPN 建立失败");
            return -1;
        }
        broadcast(ACTION_STATUS, "已连接 " + vip4);
        // fd 交给 Go 核心持有，随会话关闭释放，这里不能 close。
        return pfd.detachFd();
    }

    private void stopVpn(String message) {
        Mobile.stop();
        Thread t = worker;
        if (t != null && t != Thread.currentThread()) {
            try {
                t.join(2000);
            } catch (InterruptedException ignored) {
            }
        }
        worker = null;
        running = false;
        if (message != null) {
            broadcast(ACTION_STATUS, message);
        }
        broadcast(ACTION_STOPPED, null);
        if (Build.VERSION.SDK_INT >= 24) {
            stopForeground(STOP_FOREGROUND_REMOVE);
        } else {
            stopForeground(true);
        }
    }

    private void startForegroundNotification() {
        NotificationManager manager = getSystemService(NotificationManager.class);
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationChannel channel = new NotificationChannel(
                    CHANNEL_ID, "Meshlink", NotificationManager.IMPORTANCE_LOW);
            manager.createNotificationChannel(channel);
        }

        Intent open = new Intent(this, MainActivity.class);
        PendingIntent pending = PendingIntent.getActivity(
                this, 0, open, PendingIntent.FLAG_IMMUTABLE);

        Notification.Builder builder = Build.VERSION.SDK_INT >= 26
                ? new Notification.Builder(this, CHANNEL_ID)
                : new Notification.Builder(this);
        Notification notification = builder
                .setContentTitle("Meshlink")
                .setContentText("组网运行中")
                .setSmallIcon(R.drawable.ic_launcher)
                .setOngoing(true)
                .setContentIntent(pending)
                .build();

        if (Build.VERSION.SDK_INT >= 34) {
            try {
                startForeground(NOTIFICATION_ID, notification,
                        ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
            } catch (Throwable t) {
                startForeground(NOTIFICATION_ID, notification);
            }
        } else if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIFICATION_ID, notification, 0);
        } else {
            startForeground(NOTIFICATION_ID, notification);
        }
    }

    private void broadcast(String action, String status) {
        Intent intent = new Intent(action).setPackage(getPackageName());
        if (status != null) {
            intent.putExtra(EXTRA_STATUS, status);
        }
        sendBroadcast(intent);
    }

    @Override
    public void onDestroy() {
        stopVpn(null);
        super.onDestroy();
    }

    private static String jsonEscape(String value) {
        if (value == null) {
            return "";
        }
        StringBuilder sb = new StringBuilder(value.length() + 8);
        for (char c : value.toCharArray()) {
            switch (c) {
                case '"':
                    sb.append("\\\"");
                    break;
                case '\\':
                    sb.append("\\\\");
                    break;
                case '\n':
                    sb.append("\\n");
                    break;
                case '\r':
                    sb.append("\\r");
                    break;
                case '\t':
                    sb.append("\\t");
                    break;
                default:
                    sb.append(c);
            }
        }
        return sb.toString();
    }

    // jsonArray 把逗号分隔的子网转换为 JSON 字符串数组。
    private static String jsonArray(String csv) {
        if (csv == null || csv.trim().isEmpty()) {
            return "[]";
        }
        StringBuilder sb = new StringBuilder("[");
        boolean first = true;
        for (String item : csv.split(",")) {
            item = item.trim();
            if (item.isEmpty()) {
                continue;
            }
            if (!first) {
                sb.append(',');
            }
            sb.append('"').append(jsonEscape(item)).append('"');
            first = false;
        }
        return sb.append(']').toString();
    }
}
