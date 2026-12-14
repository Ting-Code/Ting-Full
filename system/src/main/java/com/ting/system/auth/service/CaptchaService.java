package com.ting.system.auth.service;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.exception.BizException;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.CaptchaResponse;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import javax.imageio.ImageIO;
import java.awt.BasicStroke;
import java.awt.Color;
import java.awt.Font;
import java.awt.Graphics2D;
import java.awt.RenderingHints;
import java.awt.image.BufferedImage;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.UUID;

/**
 * 图形验证码：答案存 Redis，校验一次即删，防止重放。
 */
@Service
@RequiredArgsConstructor
public class CaptchaService {

    /** 去掉 0/O、1/I/L 等容易看错的字符 */
    private static final char[] CHARS = "ABCDEFGHJKMNPQRSTUVWXYZ23456789".toCharArray();
    private static final int LENGTH = 4;
    private static final int WIDTH = 120;
    private static final int HEIGHT = 40;

    private final SecureRandom random = new SecureRandom();
    private final StringRedisTemplate redis;
    private final AuthProperties properties;

    public CaptchaResponse create() {
        StringBuilder code = new StringBuilder(LENGTH);
        for (int i = 0; i < LENGTH; i++) {
            code.append(CHARS[random.nextInt(CHARS.length)]);
        }
        String captchaId = UUID.randomUUID().toString().replace("-", "");
        redis.opsForValue().set(AuthConstants.REDIS_CAPTCHA + captchaId, code.toString(), properties.getCaptchaTtl());
        return new CaptchaResponse(captchaId, "data:image/png;base64," + render(code.toString()));
    }

    public void verify(String captchaId, String input) {
        String expected = redis.opsForValue().getAndDelete(AuthConstants.REDIS_CAPTCHA + captchaId);
        if (expected == null || input == null || !expected.equalsIgnoreCase(input.trim())) {
            throw new BizException("验证码错误或已过期");
        }
    }

    private String render(String code) {
        BufferedImage image = new BufferedImage(WIDTH, HEIGHT, BufferedImage.TYPE_INT_RGB);
        Graphics2D g = image.createGraphics();
        try {
            g.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON);
            g.setColor(new Color(245, 247, 250));
            g.fillRect(0, 0, WIDTH, HEIGHT);
            g.setStroke(new BasicStroke(1.2f));
            for (int i = 0; i < 6; i++) {
                g.setColor(randomColor(150, 210));
                g.drawLine(random.nextInt(WIDTH), random.nextInt(HEIGHT), random.nextInt(WIDTH), random.nextInt(HEIGHT));
            }
            g.setFont(new Font(Font.SANS_SERIF, Font.BOLD, 26));
            for (int i = 0; i < code.length(); i++) {
                g.setColor(randomColor(20, 120));
                double angle = Math.toRadians(random.nextInt(31) - 15);
                int x = 14 + i * 26;
                int y = 29;
                g.rotate(angle, x, y);
                g.drawString(String.valueOf(code.charAt(i)), x, y);
                g.rotate(-angle, x, y);
            }
            for (int i = 0; i < 40; i++) {
                g.setColor(randomColor(100, 200));
                g.fillRect(random.nextInt(WIDTH), random.nextInt(HEIGHT), 2, 2);
            }
        } finally {
            g.dispose();
        }
        try (ByteArrayOutputStream out = new ByteArrayOutputStream()) {
            ImageIO.write(image, "png", out);
            return Base64.getEncoder().encodeToString(out.toByteArray());
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    private Color randomColor(int min, int max) {
        return new Color(min + random.nextInt(max - min), min + random.nextInt(max - min), min + random.nextInt(max - min));
    }
}
