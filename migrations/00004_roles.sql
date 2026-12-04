-- +goose Up
-- 内置角色收成三挡（用户 / 编辑 / 管理员），外加 super-admin。
-- author 仍被用户持有时降级为同名自定义角色，没有持有者时直接删除。
UPDATE roles
   SET builtin = false,
       label = '作者',
       description = '旧版内置角色：只能写、改、删自己的文章与附件，管自己文章下的评论，不能发布。新版内置角色只有用户 / 编辑 / 管理员三挡，这条保留下来给仍持有它的账号，可自行修改或删除'
 WHERE name = 'author'
   AND EXISTS (SELECT 1 FROM user_roles WHERE role_id = roles.id);

DELETE FROM roles WHERE name = 'author' AND builtin = true;

-- +goose Down
SELECT 1;
