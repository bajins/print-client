#!/usr/bin/bash
echo '<Wix xmlns="http://schemas.microsoft.com/wix/2006/wi">'>dependencies.wxs
echo '<Fragment>
    <!-- 所有依赖 DLL 的组件组 -->
    <ComponentGroup
        Id="Dependencies"
        Directory="INSTALLFOLDER"
        Source="!(wix.DependencyDir)">'>>dependencies.wxs
for f in `ldd ${GOPATH}/bin/print-client.exe | grep -i -v Windows | sed s/" =>.*"// | sed s/"\t"// | sort`
  do echo "      <Component>
        <File Name=\"$f\" KeyPath=\"yes\"/>
      </Component>">>dependencies.wxs; done
echo '    </ComponentGroup>
  </Fragment>
</Wix>'>>dependencies.wxs
