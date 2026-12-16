BEGIN;

DELETE FROM iam.role_permissions rp
USING iam.roles r, iam.permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND p.code IN ('master:vendor:read', 'master:courier:read')
  AND r.code IN (
    'APOTEKER', 'BRANCH_MGR', 'FINANCE_MGR', 'HO_MANAGER',
    'INVENTORY_MGR', 'PERAWAT', 'PROCUREMENT_MGR'
  );

DELETE FROM iam.role_permissions rp
USING iam.roles r, iam.permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND p.code = 'master:outlet:read'
  AND r.code IN ('APOTEKER', 'BRANCH_MGR', 'FINANCE_MGR', 'HO_MANAGER', 'PERAWAT', 'PROCUREMENT_MGR');

DELETE FROM iam.role_permissions rp
USING iam.roles r, iam.permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND p.code = 'master:device:read'
  AND r.code IN ('APOTEKER', 'FINANCE_MGR', 'PERAWAT', 'PROCUREMENT_MGR');

COMMIT;
