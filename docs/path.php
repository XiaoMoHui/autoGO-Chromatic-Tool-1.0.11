<?php

// 存放IP访问记录的目录
define('IP_LOG_DIR', __DIR__ . '/ip_logs');
if (!is_dir(IP_LOG_DIR)) {
    mkdir(IP_LOG_DIR, 0755, true);
}

// 获取客户端IP
function getClientIP() {
    return $_SERVER['REMOTE_ADDR'] ?? 'unknown';
}

// 判断IP是否被拉黑
function isIPBanned($ip) {
    $banFile = IP_LOG_DIR . "/$ip.ban";
    if (!file_exists($banFile)) {
        return false;
    }
    $banExpire = (int)file_get_contents($banFile);
    if ($banExpire < time()) {
        unlink($banFile);
        return false;
    }
    return true;
}

// 拉黑IP，默认拉黑1小时
function banIP($ip, $durationSeconds = 7200) {
    $banFile = IP_LOG_DIR . "/$ip.ban";
    $expireTime = time() + $durationSeconds;
    file_put_contents($banFile, $expireTime);
}

// 记录访问时间，判断是否超过限制
function checkRateLimit($ip, $maxRequests = 20, $intervalSeconds = 3600) {
    $logFile = IP_LOG_DIR . "/$ip.log";
    $now = time();

    $times = [];
    if (file_exists($logFile)) {
        $data = file_get_contents($logFile);
        $times = json_decode($data, true);
        if (!is_array($times)) {
            $times = [];
        }
    }

    // 移除小时外的旧记录
    $times = array_filter($times, function($t) use ($now, $intervalSeconds) {
        return ($t > $now - $intervalSeconds);
    });

    if (count($times) >= $maxRequests) {
        return false;
    }

    // 记录这次访问
    $times[] = $now;
    file_put_contents($logFile, json_encode($times));
    return true;
}

if ($_SERVER['REQUEST_METHOD'] === 'POST' && (isset($_FILES['file']) || isset($_FILES['files']))) {
    $ip = getClientIP();

    if (isIPBanned($ip)) {
        http_response_code(429);
        echo "请求次数过多，您已被限制访问。";
        exit;
    }

    if (!checkRateLimit($ip, 20, 3600)) {
        banIP($ip, 3600);
        http_response_code(429);
        echo "请求次数超限，您已被限制。";
        exit;
    }

    $isBatch = isset($_FILES['files']);
    $fileSet = $isBatch ? $_FILES['files'] : $_FILES['file'];
    $files = [];

    if (is_array($fileSet['name'])) {
        foreach ($fileSet['name'] as $index => $name) {
            $files[] = [
                'name' => $name,
                'type' => $fileSet['type'][$index] ?? '',
                'tmp_name' => $fileSet['tmp_name'][$index] ?? '',
                'error' => $fileSet['error'][$index] ?? UPLOAD_ERR_NO_FILE,
                'size' => $fileSet['size'][$index] ?? 0,
            ];
        }
    } else {
        $files[] = $fileSet;
    }

    if (count($files) === 0) {
        http_response_code(400);
        echo '没有收到文件';
        exit;
    }

    $results = [];
    foreach ($files as $file) {
        $fileName = basename($file['name']);
        $success = false;
        $message = '上传失败!';

        if ($file['error'] !== UPLOAD_ERR_OK) {
            $message = '上传出错，错误码：' . $file['error'];
        } elseif ($fileName === '') {
            $message = '文件名无效';
        } elseif (move_uploaded_file($file['tmp_name'], __DIR__ . '/' . $fileName)) {
            $success = true;
            $message = '上传成功!';
        }

        $results[] = [
            'name' => $fileName,
            'success' => $success,
            'message' => $message,
        ];
    }

    if ($isBatch) {
        header('Content-Type: application/json; charset=utf-8');
        echo json_encode(['files' => $results], JSON_UNESCAPED_UNICODE);
    } else {
        $result = $results[0];
        if ($result['success']) {
            echo $result['message'];
        } else {
            http_response_code(400);
            echo $result['message'];
        }
    }
} else {
    http_response_code(405);
    echo '只支持POST上传文件';
}
