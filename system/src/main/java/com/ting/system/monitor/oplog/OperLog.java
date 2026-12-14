package com.ting.system.monitor.oplog;

import java.lang.annotation.Documented;
import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

/**
 * 标在写操作的 Controller 方法上，记一条操作日志。权限校验没过的请求不会记。
 */
@Documented
@Target(ElementType.METHOD)
@Retention(RetentionPolicy.RUNTIME)
public @interface OperLog {

    /** 业务模块，如「用户管理」 */
    String module();

    /** 操作，如「新增用户」 */
    String action();

    /** 是否记录请求参数；参数里有大段内容或不宜留存时关掉 */
    boolean saveParams() default true;
}
