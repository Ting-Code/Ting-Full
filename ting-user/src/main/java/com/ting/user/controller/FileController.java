package com.ting.user.controller;

import com.ting.common.result.R;
import com.ting.common.storage.ObjectStorage;
import com.ting.common.storage.StoredObject;
import lombok.RequiredArgsConstructor;
import org.springframework.http.MediaType;
import org.springframework.util.StringUtils;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.multipart.MultipartFile;

/**
 * 私有文件上传（对照课内 COS 私有桶；鉴权走网关 Token）。
 */
@RestController
@RequestMapping("/user/files")
@RequiredArgsConstructor
public class FileController {

    private final ObjectStorage objectStorage;

    @PostMapping(value = "/upload", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public R<StoredObject> upload(
            @RequestParam("file") MultipartFile file,
            @RequestParam(value = "dir", defaultValue = "driver/auth") String dir) throws Exception {
        if (file == null || file.isEmpty()) {
            return R.fail(400, "文件不能为空");
        }
        String original = StringUtils.hasText(file.getOriginalFilename())
                ? file.getOriginalFilename()
                : "file";
        StoredObject stored = objectStorage.uploadPrivate(
                dir,
                original,
                file.getInputStream(),
                file.getSize(),
                file.getContentType());
        return R.ok(stored);
    }
}
